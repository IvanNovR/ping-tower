package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"ping-tower/internal/config"
	"ping-tower/internal/db"
	"ping-tower/internal/repository"
	"ping-tower/internal/worker"
)

const (
	shutdownTimeout        = 10 * time.Second
	httpTransportTimeout   = 10 * time.Second
	httpTransportKeepAlive = 30 * time.Second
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

	httpClient := &http.Client{
		Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			DialContext:           (&net.Dialer{Timeout: httpTransportTimeout, KeepAlive: httpTransportKeepAlive}).DialContext,
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          100,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ExpectContinueTimeout: 1 * time.Second,
		},
	}

	targetRepository := repository.NewTargetRepository(postgresDatabase)
	checkResultRepository := repository.NewCheckResultRepository(postgresDatabase)
	checkerWorker := worker.NewChecker(
		logger,
		targetRepository,
		checkResultRepository,
		httpClient,
		time.Duration(applicationConfig.Checker.TargetSyncSec)*time.Second,
	)

	shutdownContext, stopSignal := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stopSignal()

	workerErrorChannel := make(chan error, 1)
	go func() {
		runErr := checkerWorker.Run(shutdownContext)
		if runErr != nil && !errors.Is(runErr, context.Canceled) {
			workerErrorChannel <- runErr
			return
		}
		workerErrorChannel <- nil
	}()

	var checkerRunErr error
	runResultReceived := false

	select {
	case <-shutdownContext.Done():
		logger.Info("shutdown signal received")
	case checkerRunErr = <-workerErrorChannel:
		runResultReceived = true
		if checkerRunErr != nil {
			logger.Error("checker stopped with error", "error", checkerRunErr)
			stopSignal()
		}
	}

	finalShutdownContext, cancelShutdown := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancelShutdown()

	if !runResultReceived {
		select {
		case checkerRunErr = <-workerErrorChannel:
			if checkerRunErr != nil {
				logger.Error("checker shutdown error", "error", checkerRunErr)
				os.Exit(1)
			}
		case <-finalShutdownContext.Done():
			logger.Error("checker shutdown timeout", "error", finalShutdownContext.Err())
			os.Exit(1)
		}
	}

	logger.Info("checker stopped")
}
