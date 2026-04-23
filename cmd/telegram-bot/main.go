package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"ping-tower/internal/config"
	"ping-tower/internal/db"
	"ping-tower/internal/repository"
	"ping-tower/internal/telegrambot"
)

const shutdownTimeout = 10 * time.Second

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	applicationConfig, loadConfigErr := config.Load()
	if loadConfigErr != nil {
		logger.Error("failed to load config", "error", loadConfigErr)
		os.Exit(1)
	}

	if strings.TrimSpace(applicationConfig.Telegram.Token) == "" {
		logger.Error("failed to initialize telegram bot", "error", "telegram.token is required")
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

	userRepository := repository.NewUserRepository(postgresDatabase)
	telegramRunner, runnerErr := telegrambot.NewRunner(
		logger,
		redisClient,
		userRepository,
		applicationConfig.Telegram.Token,
		applicationConfig.Telegram.OutboxQueue,
		applicationConfig.Telegram.PollTimeoutSec,
	)
	if runnerErr != nil {
		logger.Error("failed to initialize telegram runner", "error", runnerErr)
		os.Exit(1)
	}

	shutdownContext, stopSignal := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stopSignal()

	runnerErrorChannel := make(chan error, 1)
	go func() {
		runErr := telegramRunner.Run(shutdownContext)
		if runErr != nil && !errors.Is(runErr, context.Canceled) {
			runnerErrorChannel <- runErr
			return
		}
		runnerErrorChannel <- nil
	}()

	var runnerError error
	runResultReceived := false

	select {
	case <-shutdownContext.Done():
		logger.Info("shutdown signal received")
	case runnerError = <-runnerErrorChannel:
		runResultReceived = true
		if runnerError != nil {
			logger.Error("telegram bot stopped with error", "error", runnerError)
			stopSignal()
		}
	}

	finalShutdownContext, cancelShutdown := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancelShutdown()

	if !runResultReceived {
		select {
		case runnerError = <-runnerErrorChannel:
			if runnerError != nil {
				logger.Error("telegram bot shutdown error", "error", runnerError)
				os.Exit(1)
			}
		case <-finalShutdownContext.Done():
			logger.Error("telegram bot shutdown timeout", "error", finalShutdownContext.Err())
			os.Exit(1)
		}
	}

	logger.Info("telegram bot stopped")
}
