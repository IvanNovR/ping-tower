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

	"ping-tower/internal/config"
	transporthttp "ping-tower/internal/http"
	"ping-tower/internal/http/handlers"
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

	routerHandlers := handlers.New(logger)
	router := transporthttp.NewRouter(logger, routerHandlers)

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

	logger.Info("api server stopped")
}
