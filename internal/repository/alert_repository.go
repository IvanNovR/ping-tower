package repository

import (
	"context"
	"fmt"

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
