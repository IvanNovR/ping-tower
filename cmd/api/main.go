package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	jwtmanager "ping-tower/internal/auth"
	"ping-tower/internal/config"
	"ping-tower/internal/db"
	transporthttp "ping-tower/internal/http"
	"ping-tower/internal/http/handlers"
	"ping-tower/internal/service"
)

const (
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 10 * time.Second
	writeTimeout      = 15 * time.Second
	idleTimeout       = 60 * time.Second
	shutdownTimeout   = 10 * time.Second
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	applicationConfig, err := config.Load()
	if err != nil {
		logger.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	postgresDatabase, err := db.NewPostgres(applicationConfig.Postgres)
	if err != nil {
		logger.Error("failed to initialize postgres", "error", err)
		os.Exit(1)
	}

	redisClient, err := db.NewRedis(applicationConfig.Redis)
	if err != nil {
		logger.Error("failed to initialize redis", "error", err)
		os.Exit(1)
	}
	logger.Info("redis initialized")

	tokenManager, err := jwtmanager.NewManager(applicationConfig.JWT)
	if err != nil {
		logger.Error("failed to initialize jwt manager", "error", err)
		os.Exit(1)
	}

	alertService := service.NewAlertService(postgresDatabase)
	authService := service.NewUserService(
		logger,
		postgresDatabase,
		redisClient,
		tokenManager,
		time.Duration(applicationConfig.Telegram.LinkTokenTTLSec)*time.Second,
	)
	targetService := service.NewTargetService(postgresDatabase)

	if migrateErr := db.AutoMigrate(postgresDatabase); migrateErr != nil {
		logger.Error("failed to run automigrate", "error", migrateErr)
		os.Exit(1)
	}
	logger.Info("postgres initialized and automigrate completed")

	sqlDatabase, err := postgresDatabase.DB()
	if err != nil {
		logger.Error("failed to get sql db handle", "error", err)
		os.Exit(1)
	}

	routerHandlers := handlers.New(
		logger,
		alertService,
		authService,
		targetService,
		applicationConfig.Telegram.BotUsername,
	)
	router := transporthttp.NewRouter(logger, routerHandlers, tokenManager)

	serverAddress := fmt.Sprintf(":%d", applicationConfig.API.Port)
	apiServer := &http.Server{
		Addr:              serverAddress,
		Handler:           router,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}

	serverContext, stopSignal := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stopSignal()

	go func() {
		logger.Info("api server started", "address", serverAddress)
		if serveErr := apiServer.ListenAndServe(); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			logger.Error("api server stopped with error", "error", serveErr)
			stopSignal()
		}
	}()

	<-serverContext.Done()
	logger.Info("shutdown signal received")

	shutdownContext, shutdownCancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer shutdownCancel()

	if shutdownErr := apiServer.Shutdown(shutdownContext); shutdownErr != nil {
		logger.Error("failed to shutdown api server gracefully", "error", shutdownErr)
		os.Exit(1)
	}

	if closeErr := sqlDatabase.Close(); closeErr != nil {
		logger.Error("failed to close postgres connection", "error", closeErr)
	}

	if closeErr := redisClient.Close(); closeErr != nil {
		logger.Error("failed to close redis connection", "error", closeErr)
	}

	logger.Info("api server stopped")
}
