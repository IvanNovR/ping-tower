package worker

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"ping-tower/internal/models"
)

const (
	defaultTargetSyncInterval = 30 * time.Second
	minimumTargetIntervalSec  = 10
	minimumTargetTimeoutSec   = 1
	checkerUserAgent          = "ping-tower-checker/1.0"
)

// TargetReader describes target source for checker.
type TargetReader interface {
	ListActive(context.Context) ([]models.Target, error)
}

// CheckResultWriter describes check result persistence for checker.
type CheckResultWriter interface {
	Create(context.Context, *models.CheckResult) error
}

// Checker schedules and executes periodic probes for active targets.
type Checker struct {
	logger            *slog.Logger
	targetReader      TargetReader
	checkResultWriter CheckResultWriter
	httpClient        *http.Client
	targetSyncPeriod  time.Duration

	stateMutex sync.Mutex
	runners    map[string]*targetRunner
}

type targetRunner struct {
	target models.Target
	cancel context.CancelFunc
	done   chan struct{}
}

// NewChecker creates checker worker instance.
func NewChecker(
	logger *slog.Logger,
	targetReader TargetReader,
	checkResultWriter CheckResultWriter,
	httpClient *http.Client,
	targetSyncPeriod time.Duration,
) *Checker {
	effectiveSyncPeriod := targetSyncPeriod
	if effectiveSyncPeriod <= 0 {
		effectiveSyncPeriod = defaultTargetSyncInterval
	}

	return &Checker{
		logger:            logger,
		targetReader:      targetReader,
		checkResultWriter: checkResultWriter,
		httpClient:        httpClient,
		targetSyncPeriod:  effectiveSyncPeriod,
		runners:           make(map[string]*targetRunner),
	}
}

// Run starts checker loop and blocks until context cancellation.
func (checker *Checker) Run(ctx context.Context) error {
	if syncErr := checker.syncTargets(ctx); syncErr != nil {
		return fmt.Errorf("initial sync targets: %w", syncErr)
	}

	syncTicker := time.NewTicker(checker.targetSyncPeriod)
	defer syncTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			checker.stopAllRunners()
			return nil
		case <-syncTicker.C:
			if syncErr := checker.syncTargets(ctx); syncErr != nil {
				checker.logger.Error("failed to sync active targets", "error", syncErr)
			}
		}
	}
}

func (checker *Checker) syncTargets(ctx context.Context) error {
	activeTargets, listErr := checker.targetReader.ListActive(ctx)
	if listErr != nil {
		return fmt.Errorf("list active targets: %w", listErr)
	}

	activeTargetByID := make(map[string]models.Target, len(activeTargets))
	for _, activeTarget := range activeTargets {
		activeTargetByID[activeTarget.ID] = activeTarget
	}

	checker.stateMutex.Lock()
	defer checker.stateMutex.Unlock()

	for targetID, runner := range checker.runners {
		nextTarget, isStillActive := activeTargetByID[targetID]
		if !isStillActive {
			runner.cancel()
			delete(checker.runners, targetID)
			checker.logger.Info("stopped checker runner", "target_id", targetID)
			continue
		}

		if shouldRestartRunner(runner.target, nextTarget) {
			runner.cancel()
			delete(checker.runners, targetID)
			checker.startRunnerLocked(nextTarget)
			checker.logger.Info("restarted checker runner", "target_id", targetID)
		}
	}

	for _, activeTarget := range activeTargets {
		if _, exists := checker.runners[activeTarget.ID]; exists {
			continue
		}

		checker.startRunnerLocked(activeTarget)
		checker.logger.Info("started checker runner", "target_id", activeTarget.ID)
	}

	return nil
}

func (checker *Checker) startRunnerLocked(target models.Target) {
	runnerContext, runnerCancel := context.WithCancel(context.Background())
	runner := &targetRunner{
		target: target,
		cancel: runnerCancel,
		done:   make(chan struct{}),
	}
	checker.runners[target.ID] = runner

	go func() {
		defer close(runner.done)
		checker.runTargetLoop(runnerContext, target)
	}()
}

func (checker *Checker) runTargetLoop(ctx context.Context, target models.Target) {
	targetInterval := normalizeTargetInterval(target.IntervalSec)
	intervalTicker := time.NewTicker(targetInterval)
	defer intervalTicker.Stop()

	checker.executeCheck(ctx, target)

	for {
		select {
		case <-ctx.Done():
			return
		case <-intervalTicker.C:
			checker.executeCheck(ctx, target)
		}
	}
}

func (checker *Checker) executeCheck(ctx context.Context, target models.Target) {
	requestTimeout := normalizeTargetTimeout(target.TimeoutSec)
	requestContext, cancelRequest := context.WithTimeout(ctx, requestTimeout)
	defer cancelRequest()

	request, buildRequestErr := http.NewRequestWithContext(requestContext, target.Method, target.URL, nil)
	if buildRequestErr != nil {
		checker.logger.Error("failed to build request", "target_id", target.ID, "error", buildRequestErr)
		checker.persistCheckResult(ctx, target.ID, 0, 0, false, buildRequestErr.Error())
		return
	}
	request.Header.Set("User-Agent", checkerUserAgent)
	for requestHeaderName, requestHeaderValue := range target.RequestHeaders {
		trimmedHeaderName := strings.TrimSpace(requestHeaderName)
		if trimmedHeaderName == "" {
			continue
		}
		request.Header.Set(trimmedHeaderName, requestHeaderValue)
	}

	startedAt := time.Now()
	response, requestErr := checker.httpClient.Do(request)
	responseDurationMS := int(time.Since(startedAt).Milliseconds())

	statusCode := 0
	errorMessage := ""
	success := false

	if response != nil {
		statusCode = response.StatusCode
		_, _ = io.Copy(io.Discard, response.Body)
		_ = response.Body.Close()
	}

	if requestErr != nil {
		errorMessage = requestErr.Error()
	} else if statusCode >= http.StatusBadRequest {
		errorMessage = fmt.Sprintf("unexpected status code: %d", statusCode)
	} else {
		success = true
	}

	if persistErr := checker.persistCheckResult(ctx, target.ID, statusCode, responseDurationMS, success, errorMessage); persistErr != nil {
		checker.logger.Error("failed to persist check result", "target_id", target.ID, "error", persistErr)
		return
	}

	if success {
		checker.logger.Info(
			"target check completed",
			"target_id", target.ID,
			"status_code", statusCode,
			"response_time_ms", responseDurationMS,
		)
		return
	}

	checker.logger.Warn(
		"target check failed",
		"target_id", target.ID,
		"status_code", statusCode,
		"response_time_ms", responseDurationMS,
		"error", errorMessage,
	)
}

func (checker *Checker) persistCheckResult(
	ctx context.Context,
	targetID string,
	statusCode int,
	responseDurationMS int,
	success bool,
	errorMessage string,
) error {
	checkResult := &models.CheckResult{
		TargetID:       targetID,
		StatusCode:     statusCode,
		ResponseTimeMS: responseDurationMS,
		Success:        success,
		ErrorMsg:       errorMessage,
		CheckedAt:      time.Now().UTC(),
	}

	createErr := checker.checkResultWriter.Create(ctx, checkResult)
	if createErr != nil {
		return fmt.Errorf("create check result: %w", createErr)
	}

	return nil
}

func (checker *Checker) stopAllRunners() {
	checker.stateMutex.Lock()
	runnersSnapshot := make([]*targetRunner, 0, len(checker.runners))
	for _, runner := range checker.runners {
		runnersSnapshot = append(runnersSnapshot, runner)
	}
	checker.runners = make(map[string]*targetRunner)
	checker.stateMutex.Unlock()

	for _, runner := range runnersSnapshot {
		runner.cancel()
	}

	for _, runner := range runnersSnapshot {
		<-runner.done
	}
}

func shouldRestartRunner(currentTarget models.Target, nextTarget models.Target) bool {
	if !strings.EqualFold(currentTarget.Method, nextTarget.Method) {
		return true
	}

	if !headersEqual(currentTarget.RequestHeaders, nextTarget.RequestHeaders) {
		return true
	}

	return currentTarget.URL != nextTarget.URL ||
		currentTarget.IntervalSec != nextTarget.IntervalSec ||
		currentTarget.TimeoutSec != nextTarget.TimeoutSec
}

func headersEqual(leftHeaders map[string]string, rightHeaders map[string]string) bool {
	if len(leftHeaders) != len(rightHeaders) {
		return false
	}

	for leftHeaderName, leftHeaderValue := range leftHeaders {
		rightHeaderValue, exists := rightHeaders[leftHeaderName]
		if !exists || rightHeaderValue != leftHeaderValue {
			return false
		}
	}

	return true
}

func normalizeTargetInterval(intervalSec int) time.Duration {
	effectiveIntervalSec := intervalSec
	if effectiveIntervalSec < minimumTargetIntervalSec {
		effectiveIntervalSec = minimumTargetIntervalSec
	}

	return time.Duration(effectiveIntervalSec) * time.Second
}

func normalizeTargetTimeout(timeoutSec int) time.Duration {
	effectiveTimeoutSec := timeoutSec
	if effectiveTimeoutSec < minimumTargetTimeoutSec {
		effectiveTimeoutSec = minimumTargetTimeoutSec
	}

	return time.Duration(effectiveTimeoutSec) * time.Second
}
