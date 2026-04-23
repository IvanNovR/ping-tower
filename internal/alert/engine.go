package alert

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"ping-tower/internal/models"
)

const (
	defaultEvaluateInterval = 15 * time.Second
	defaultCooldownDuration = 5 * time.Minute
	consecutiveFailureLimit = 3
)

// TargetReader describes target source for alert engine.
type TargetReader interface {
	ListActive(context.Context) ([]models.Target, error)
}

// CheckResultReader describes check result source for alert engine.
type CheckResultReader interface {
	ListLatestByTarget(context.Context, string, int) ([]models.CheckResult, error)
}

// AlertRepository describes alert persistence operations for engine.
type AlertRepository interface {
	FindLatestByTarget(context.Context, string) (*models.Alert, error)
	Create(context.Context, *models.Alert) error
	Resolve(context.Context, string, string, time.Time) error
}

// UserReader provides user lookup for target owner.
type UserReader interface {
	FindByID(context.Context, string) (*models.User, error)
}

// NotificationPublisher pushes alert notifications to telegram outbox.
type NotificationPublisher interface {
	Publish(context.Context, int64, string) error
}

// Engine evaluates checks and opens/resolves incidents.
type Engine struct {
	logger            *slog.Logger
	targetReader      TargetReader
	checkResultReader CheckResultReader
	alertRepository   AlertRepository
	userReader        UserReader
	redisClient       *redis.Client
	notificationPub   NotificationPublisher
	evaluateInterval  time.Duration
	cooldownDuration  time.Duration
}

// NewEngine creates an alert evaluation engine.
func NewEngine(
	logger *slog.Logger,
	targetReader TargetReader,
	checkResultReader CheckResultReader,
	alertRepository AlertRepository,
	userReader UserReader,
	redisClient *redis.Client,
	notificationPublisher NotificationPublisher,
	evaluateInterval time.Duration,
	cooldownDuration time.Duration,
) *Engine {
	effectiveEvaluateInterval := evaluateInterval
	if effectiveEvaluateInterval <= 0 {
		effectiveEvaluateInterval = defaultEvaluateInterval
	}

	effectiveCooldownDuration := cooldownDuration
	if effectiveCooldownDuration <= 0 {
		effectiveCooldownDuration = defaultCooldownDuration
	}

	return &Engine{
		logger:            logger,
		targetReader:      targetReader,
		checkResultReader: checkResultReader,
		alertRepository:   alertRepository,
		userReader:        userReader,
		redisClient:       redisClient,
		notificationPub:   notificationPublisher,
		evaluateInterval:  effectiveEvaluateInterval,
		cooldownDuration:  effectiveCooldownDuration,
	}
}

// Run starts periodic evaluation loop until context cancellation.
func (engine *Engine) Run(ctx context.Context) error {
	if evaluationErr := engine.evaluateOnce(ctx); evaluationErr != nil {
		return fmt.Errorf("evaluate alerts: %w", evaluationErr)
	}

	evaluationTicker := time.NewTicker(engine.evaluateInterval)
	defer evaluationTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-evaluationTicker.C:
			if evaluationErr := engine.evaluateOnce(ctx); evaluationErr != nil {
				engine.logger.Error("alert evaluation failed", "error", evaluationErr)
			}
		}
	}
}

func (engine *Engine) evaluateOnce(ctx context.Context) error {
	activeTargets, listErr := engine.targetReader.ListActive(ctx)
	if listErr != nil {
		return fmt.Errorf("list active targets: %w", listErr)
	}

	for _, activeTarget := range activeTargets {
		if targetErr := engine.evaluateTarget(ctx, activeTarget); targetErr != nil {
			engine.logger.Error("target evaluation failed", "target_id", activeTarget.ID, "error", targetErr)
		}
	}

	return nil
}

func (engine *Engine) evaluateTarget(ctx context.Context, target models.Target) error {
	latestCheckResults, listErr := engine.checkResultReader.ListLatestByTarget(ctx, target.ID, consecutiveFailureLimit)
	if listErr != nil {
		return fmt.Errorf("list latest checks: %w", listErr)
	}
	if len(latestCheckResults) == 0 {
		return nil
	}

	latestAlert, findErr := engine.alertRepository.FindLatestByTarget(ctx, target.ID)
	hasExistingAlert := findErr == nil
	if findErr != nil && !errors.Is(findErr, gorm.ErrRecordNotFound) {
		return fmt.Errorf("find latest alert: %w", findErr)
	}

	latestCheckResult := latestCheckResults[0]
	consecutiveFailureCount := countConsecutiveFailures(latestCheckResults)
	shouldFire := consecutiveFailureCount >= consecutiveFailureLimit

	ownerUser, ownerUserErr := engine.userReader.FindByID(ctx, target.OwnerID)
	if ownerUserErr != nil {
		if errors.Is(ownerUserErr, gorm.ErrRecordNotFound) {
			engine.logger.Warn("target owner not found", "target_id", target.ID, "owner_id", target.OwnerID)
			ownerUser = nil
		} else {
			return fmt.Errorf("find target owner: %w", ownerUserErr)
		}
	}

	if shouldFire {
		if hasExistingAlert && latestAlert.Status == models.AlertStatusFiring {
			return nil
		}

		return engine.openFiringAlert(ctx, target, ownerUser, latestCheckResult, consecutiveFailureCount)
	}

	if hasExistingAlert && latestAlert.Status == models.AlertStatusFiring && latestCheckResult.Success {
		return engine.resolveFiringAlert(ctx, target, ownerUser, *latestAlert, latestCheckResult)
	}

	return nil
}

func (engine *Engine) openFiringAlert(
	ctx context.Context,
	target models.Target,
	ownerUser *models.User,
	latestCheckResult models.CheckResult,
	consecutiveFailureCount int,
) error {
	notificationMessage := buildFiringMessage(target, latestCheckResult, consecutiveFailureCount)
	telegramMessageID := int64(0)
	engine.publishNotification(ctx, target.ID, ownerUser, models.AlertStatusFiring, notificationMessage)

	alertID, alertIDErr := generateAlertID()
	if alertIDErr != nil {
		return fmt.Errorf("generate alert id: %w", alertIDErr)
	}

	now := time.Now().UTC()
	newAlert := &models.Alert{
		ID:            alertID,
		TargetID:      target.ID,
		Status:        models.AlertStatusFiring,
		Message:       notificationMessage,
		TelegramMsgID: telegramMessageID,
		FiredAt:       now,
		ResolvedAt:    nil,
	}

	if createErr := engine.alertRepository.Create(ctx, newAlert); createErr != nil {
		return fmt.Errorf("create firing alert: %w", createErr)
	}

	engine.logger.Warn("firing alert created", "target_id", target.ID)
	return nil
}

func (engine *Engine) resolveFiringAlert(
	ctx context.Context,
	target models.Target,
	ownerUser *models.User,
	firingAlert models.Alert,
	latestCheckResult models.CheckResult,
) error {
	resolvedMessage := buildResolvedMessage(target, latestCheckResult)
	resolvedAt := time.Now().UTC()

	if resolveErr := engine.alertRepository.Resolve(ctx, firingAlert.ID, resolvedMessage, resolvedAt); resolveErr != nil {
		return fmt.Errorf("resolve firing alert: %w", resolveErr)
	}

	engine.publishNotification(ctx, target.ID, ownerUser, models.AlertStatusResolved, resolvedMessage)

	engine.logger.Info("alert resolved", "target_id", target.ID, "alert_id", firingAlert.ID)
	return nil
}

func (engine *Engine) publishNotification(
	ctx context.Context,
	targetID string,
	ownerUser *models.User,
	status string,
	message string,
) {
	if engine.notificationPub == nil || ownerUser == nil || ownerUser.TelegramChatID == nil {
		return
	}

	if !engine.allowNotification(ctx, targetID, status) {
		return
	}

	if publishErr := engine.notificationPub.Publish(ctx, *ownerUser.TelegramChatID, message); publishErr != nil {
		engine.logger.Error("failed to publish telegram notification", "target_id", targetID, "status", status, "error", publishErr)
	}
}

func (engine *Engine) allowNotification(ctx context.Context, targetID string, status string) bool {
	cooldownKey := fmt.Sprintf("alert:cooldown:%s:%s", targetID, status)
	setResult, setErr := engine.redisClient.SetNX(ctx, cooldownKey, "1", engine.cooldownDuration).Result()
	if setErr != nil {
		engine.logger.Error("failed to set cooldown key", "target_id", targetID, "status", status, "error", setErr)
		return false
	}

	return setResult
}

func countConsecutiveFailures(checkResults []models.CheckResult) int {
	consecutiveFailureCount := 0
	for _, checkResult := range checkResults {
		if checkResult.Success {
			break
		}
		consecutiveFailureCount++
	}

	return consecutiveFailureCount
}

func buildFiringMessage(target models.Target, latestCheckResult models.CheckResult, consecutiveFailureCount int) string {
	errorPart := strings.TrimSpace(latestCheckResult.ErrorMsg)
	if errorPart == "" {
		errorPart = fmt.Sprintf("status=%d", latestCheckResult.StatusCode)
	}

	return fmt.Sprintf(
		"ALERT firing\nname=%s\nurl=%s\nfailures=%d\nerror=%s\nchecked_at=%s",
		target.Name,
		target.URL,
		consecutiveFailureCount,
		errorPart,
		latestCheckResult.CheckedAt.UTC().Format(time.RFC3339),
	)
}

func buildResolvedMessage(target models.Target, latestCheckResult models.CheckResult) string {
	return fmt.Sprintf(
		"ALERT resolved\nname=%s\nurl=%s\nstatus=%d\nresponse_ms=%d\nchecked_at=%s",
		target.Name,
		target.URL,
		latestCheckResult.StatusCode,
		latestCheckResult.ResponseTimeMS,
		latestCheckResult.CheckedAt.UTC().Format(time.RFC3339),
	)
}

func generateAlertID() (string, error) {
	uuidBytes := make([]byte, 16)
	if _, randomErr := rand.Read(uuidBytes); randomErr != nil {
		return "", randomErr
	}

	uuidBytes[6] = (uuidBytes[6] & 0x0f) | 0x40
	uuidBytes[8] = (uuidBytes[8] & 0x3f) | 0x80

	return fmt.Sprintf(
		"%08x-%04x-%04x-%04x-%012x",
		uuidBytes[0:4],
		uuidBytes[4:6],
		uuidBytes[6:8],
		uuidBytes[8:10],
		uuidBytes[10:16],
	), nil
}
