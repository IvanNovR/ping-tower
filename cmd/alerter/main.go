package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"ping-tower/internal/alert"
	"ping-tower/internal/config"
	"ping-tower/internal/db"
	"ping-tower/internal/repository"
)

const (
	shutdownTimeout = 10 * time.Second
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	applicationConfig, loadConfigErr := config.Load()
	if loadConfigErr != nil {
		logger.Error("failed to load config", "error", loadConfigErr)
		os.Exit(1)
	}

	postgresDatabase, postgresErr := db.NewPostgres(applicationConfig.Postgres)
	if postgresErr != nil {
		logger.Error("failed to initialize postgres", "error", postgresErr)
		os.Exit(1)
	}

	sqlDatabase, sqlDatabaseErr := postgresDatabase.DB()
	if sqlDatabaseErr != nil {
		logger.Error("failed to get sql db handle", "error", sqlDatabaseErr)
		os.Exit(1)
	}
	defer func() {
		if closeErr := sqlDatabase.Close(); closeErr != nil {
			logger.Error("failed to close postgres connection", "error", closeErr)
		}
	}()

	redisClient, redisErr := db.NewRedis(applicationConfig.Redis)
	if redisErr != nil {
		logger.Error("failed to initialize redis", "error", redisErr)
		os.Exit(1)
	}
	defer func() {
		if closeErr := redisClient.Close(); closeErr != nil {
			logger.Error("failed to close redis connection", "error", closeErr)
		}
	}()

	targetRepository := repository.NewTargetRepository(postgresDatabase)
	checkResultRepository := repository.NewCheckResultRepository(postgresDatabase)
	alertRepository := repository.NewAlertRepository(postgresDatabase)
	userRepository := repository.NewUserRepository(postgresDatabase)
	outboxPublisher := alert.NewOutboxPublisher(redisClient, applicationConfig.Telegram.OutboxQueue)

	alertEngine := alert.NewEngine(
		logger,
		targetRepository,
		checkResultRepository,
		alertRepository,
		userRepository,
		redisClient,
		outboxPublisher,
		time.Duration(applicationConfig.Alerter.EvaluateIntervalSec)*time.Second,
		time.Duration(applicationConfig.Alerter.CooldownSec)*time.Second,
	)

	shutdownContext, stopSignal := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stopSignal()

	engineErrorChannel := make(chan error, 1)
	go func() {
		runErr := alertEngine.Run(shutdownContext)
		if runErr != nil && !errors.Is(runErr, context.Canceled) {
			engineErrorChannel <- runErr
			return
		}
		engineErrorChannel <- nil
	}()

	var engineRunErr error
	runResultReceived := false

	select {
	case <-shutdownContext.Done():
		logger.Info("shutdown signal received")
	case engineRunErr = <-engineErrorChannel:
		runResultReceived = true
		if engineRunErr != nil {
			logger.Error("alerter stopped with error", "error", engineRunErr)
			stopSignal()
		}
	}

	finalShutdownContext, cancelShutdown := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancelShutdown()

	if !runResultReceived {
		select {
		case engineRunErr = <-engineErrorChannel:
			if engineRunErr != nil {
				logger.Error("alerter shutdown error", "error", engineRunErr)
				os.Exit(1)
			}
		case <-finalShutdownContext.Done():
			logger.Error("alerter shutdown timeout", "error", finalShutdownContext.Err())
			os.Exit(1)
		}
	}

	logger.Info("alerter stopped")
}
