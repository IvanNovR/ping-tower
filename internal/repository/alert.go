package repository

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"

	"ping-tower/internal/models"
)

// AlertRepository provides alert read operations.
type AlertRepository struct {
	database *gorm.DB
}

// NewAlertRepository creates an alert repository.
func NewAlertRepository(database *gorm.DB) *AlertRepository {
	return &AlertRepository{database: database}
}

// ListAll returns all alerts with pagination.
func (repository *AlertRepository) ListAll(context context.Context, limit int, offset int) ([]models.Alert, error) {
	var alerts []models.Alert
	queryErr := repository.database.WithContext(context).
		Order("fired_at DESC").
		Limit(limit).
		Offset(offset).
		Find(&alerts).Error
	if queryErr != nil {
		return nil, fmt.Errorf("list all alerts: %w", queryErr)
	}

	return alerts, nil
}

// ListByOwner returns alerts for targets owned by the specified user.
func (repository *AlertRepository) ListByOwner(context context.Context, ownerID string, limit int, offset int) ([]models.Alert, error) {
	var alerts []models.Alert
	queryErr := repository.database.WithContext(context).
		Model(&models.Alert{}).
		Joins("JOIN targets ON targets.id = alerts.target_id").
		Where("targets.owner_id = ?", ownerID).
		Order("alerts.fired_at DESC").
		Limit(limit).
		Offset(offset).
		Find(&alerts).Error
	if queryErr != nil {
		return nil, fmt.Errorf("list alerts by owner: %w", queryErr)
	}

	return alerts, nil
}

// FindLatestByTarget returns the latest alert for the target.
func (repository *AlertRepository) FindLatestByTarget(context context.Context, targetID string) (*models.Alert, error) {
	var latestAlert models.Alert
	queryErr := repository.database.WithContext(context).
		Model(&models.Alert{}).
		Where("target_id = ?", targetID).
		Order("fired_at DESC").
		First(&latestAlert).Error
	if queryErr != nil {
		return nil, fmt.Errorf("find latest alert by target: %w", queryErr)
	}

	return &latestAlert, nil
}

// Create inserts a new alert row.
func (repository *AlertRepository) Create(context context.Context, alert *models.Alert) error {
	createErr := repository.database.WithContext(context).Create(alert).Error
	if createErr != nil {
		return fmt.Errorf("create alert: %w", createErr)
	}

	return nil
}

// Resolve marks active firing alert as resolved.
func (repository *AlertRepository) Resolve(context context.Context, alertID string, message string, resolvedAt time.Time) error {
	updateResult := repository.database.WithContext(context).
		Model(&models.Alert{}).
		Where("id = ?", alertID).
		Updates(map[string]interface{}{
			"status":      models.AlertStatusResolved,
			"message":     message,
			"resolved_at": resolvedAt,
		})
	if updateResult.Error != nil {
		return fmt.Errorf("resolve alert: %w", updateResult.Error)
	}

	if updateResult.RowsAffected == 0 {
		return fmt.Errorf("resolve alert: %w", gorm.ErrRecordNotFound)
	}

	return nil
}
