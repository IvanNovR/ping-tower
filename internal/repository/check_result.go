package repository

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"ping-tower/internal/models"
)

// CheckResultRepository persists probe execution results.
type CheckResultRepository struct {
	database *gorm.DB
}

// NewCheckResultRepository creates a result repository.
func NewCheckResultRepository(database *gorm.DB) *CheckResultRepository {
	return &CheckResultRepository{database: database}
}

// Create inserts a new check result row.
func (repository *CheckResultRepository) Create(context context.Context, checkResult *models.CheckResult) error {
	createErr := repository.database.WithContext(context).Create(checkResult).Error
	if createErr != nil {
		return fmt.Errorf("create check result: %w", createErr)
	}

	return nil
}

// ListLatestByTarget returns latest check results for target ordered by checked_at desc.
func (repository *CheckResultRepository) ListLatestByTarget(context context.Context, targetID string, limit int) ([]models.CheckResult, error) {
	var checkResults []models.CheckResult
	queryErr := repository.database.WithContext(context).
		Model(&models.CheckResult{}).
		Where("target_id = ?", targetID).
		Order("checked_at DESC").
		Limit(limit).
		Find(&checkResults).Error
	if queryErr != nil {
		return nil, fmt.Errorf("list latest check results by target: %w", queryErr)
	}

	return checkResults, nil
}

// ListByTarget returns check results for target ordered by checked_at desc with pagination.
func (repository *CheckResultRepository) ListByTarget(
	context context.Context,
	targetID string,
	limit int,
	offset int,
) ([]models.CheckResult, error) {
	var checkResults []models.CheckResult
	queryErr := repository.database.WithContext(context).
		Model(&models.CheckResult{}).
		Where("target_id = ?", targetID).
		Order("checked_at DESC").
		Limit(limit).
		Offset(offset).
		Find(&checkResults).Error
	if queryErr != nil {
		return nil, fmt.Errorf("list check results by target: %w", queryErr)
	}

	return checkResults, nil
}
