package repository

import (
	"context"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"ping-tower/internal/models"
)

// TargetRepository provides target persistence operations.
type TargetRepository struct {
	database *gorm.DB
}

// TargetFilter contains optional query filters for target search.
type TargetFilter struct {
	NameContains *string
	URLContains  *string
	ProbeType    *string
	Method       *string
	IsActive     *bool
}

// NewTargetRepository creates a target repository.
func NewTargetRepository(database *gorm.DB) *TargetRepository {
	return &TargetRepository{database: database}
}

// Create inserts a new monitoring target.
func (repository *TargetRepository) Create(context context.Context, target *models.Target) error {
	createErr := repository.database.WithContext(context).Create(target).Error
	if createErr != nil {
		return fmt.Errorf("create target: %w", createErr)
	}

	return nil
}

// ListByOwner returns targets for a specific owner with pagination.
func (repository *TargetRepository) ListByOwner(
	context context.Context,
	ownerID string,
	filter TargetFilter,
	limit int,
	offset int,
) ([]models.Target, error) {
	var targets []models.Target
	queryBuilder := repository.database.WithContext(context).
		Model(&models.Target{}).
		Where("owner_id = ?", ownerID)
	queryBuilder = applyTargetFilter(queryBuilder, filter)

	queryErr := queryBuilder.
		Order("created_at DESC").
		Limit(limit).
		Offset(offset).
		Find(&targets).Error
	if queryErr != nil {
		return nil, fmt.Errorf("list targets by owner: %w", queryErr)
	}

	return targets, nil
}

// ListAll returns all targets with pagination.
func (repository *TargetRepository) ListAll(context context.Context, filter TargetFilter, limit int, offset int) ([]models.Target, error) {
	var targets []models.Target
	queryBuilder := repository.database.WithContext(context).Model(&models.Target{})
	queryBuilder = applyTargetFilter(queryBuilder, filter)

	queryErr := queryBuilder.
		Order("created_at DESC").
		Limit(limit).
		Offset(offset).
		Find(&targets).Error
	if queryErr != nil {
		return nil, fmt.Errorf("list all targets: %w", queryErr)
	}

	return targets, nil
}

// ListActive returns all active targets ordered by creation time.
func (repository *TargetRepository) ListActive(context context.Context) ([]models.Target, error) {
	var activeTargets []models.Target
	queryErr := repository.database.WithContext(context).
		Model(&models.Target{}).
		Where("is_active = ?", true).
		Order("created_at ASC").
		Find(&activeTargets).Error
	if queryErr != nil {
		return nil, fmt.Errorf("list active targets: %w", queryErr)
	}

	return activeTargets, nil
}

// FindByID returns a target by id.
func (repository *TargetRepository) FindByID(context context.Context, targetID string) (*models.Target, error) {
	var target models.Target
	queryErr := repository.database.WithContext(context).Where("id = ?", targetID).First(&target).Error
	if queryErr != nil {
		return nil, fmt.Errorf("find target by id: %w", queryErr)
	}

	return &target, nil
}

// TargetStatsRow is a DB aggregation projection for target stats.
type TargetStatsRow struct {
	Uptime24h     float64 `gorm:"column:uptime_24h"`
	AvgResponseMS int64   `gorm:"column:avg_response_ms"`
	Errors        int64   `gorm:"column:errors"`
}

// GetStats24h returns aggregated target stats for the last 24 hours.
func (repository *TargetRepository) GetStats24h(context context.Context, targetID string, since time.Time) (*TargetStatsRow, error) {
	var stats TargetStatsRow
	queryErr := repository.database.WithContext(context).
		Model(&models.CheckResult{}).
		Select(
			"COALESCE(AVG(CASE WHEN success THEN 100.0 ELSE 0.0 END), 0)::double precision AS uptime_24h, "+
				"COALESCE(ROUND(AVG(response_time_ms)), 0)::bigint AS avg_response_ms, "+
				"COALESCE(SUM(CASE WHEN success THEN 0 ELSE 1 END), 0) AS errors",
		).
		Where("target_id = ?", targetID).
		Where("checked_at >= ?", since).
		Scan(&stats).Error
	if queryErr != nil {
		return nil, fmt.Errorf("aggregate target stats: %w", queryErr)
	}

	return &stats, nil
}

// UpdateFields updates target fields by id.
func (repository *TargetRepository) UpdateFields(context context.Context, targetID string, updates map[string]interface{}) error {
	result := repository.database.WithContext(context).Model(&models.Target{}).Where("id = ?", targetID).Updates(updates)
	if result.Error != nil {
		return fmt.Errorf("update target fields: %w", result.Error)
	}

	if result.RowsAffected == 0 {
		return fmt.Errorf("update target fields: %w", gorm.ErrRecordNotFound)
	}

	return nil
}

// DeleteByID permanently removes target by id.
func (repository *TargetRepository) DeleteByID(context context.Context, targetID string) error {
	result := repository.database.WithContext(context).Where("id = ?", targetID).Delete(&models.Target{})
	if result.Error != nil {
		return fmt.Errorf("delete target by id: %w", result.Error)
	}

	if result.RowsAffected == 0 {
		return fmt.Errorf("delete target by id: %w", gorm.ErrRecordNotFound)
	}

	return nil
}

func applyTargetFilter(queryBuilder *gorm.DB, filter TargetFilter) *gorm.DB {
	if filter.NameContains != nil && strings.TrimSpace(*filter.NameContains) != "" {
		queryBuilder = queryBuilder.Where("name ILIKE ?", "%"+strings.TrimSpace(*filter.NameContains)+"%")
	}

	if filter.URLContains != nil && strings.TrimSpace(*filter.URLContains) != "" {
		queryBuilder = queryBuilder.Where("url ILIKE ?", "%"+strings.TrimSpace(*filter.URLContains)+"%")
	}

	if filter.Method != nil && strings.TrimSpace(*filter.Method) != "" {
		queryBuilder = queryBuilder.Where("method = ?", strings.TrimSpace(*filter.Method))
	}

	if filter.ProbeType != nil && strings.TrimSpace(*filter.ProbeType) != "" {
		queryBuilder = queryBuilder.Where("probe_type = ?", strings.TrimSpace(*filter.ProbeType))
	}

	if filter.IsActive != nil {
		queryBuilder = queryBuilder.Where("is_active = ?", *filter.IsActive)
	}

	return queryBuilder
}
