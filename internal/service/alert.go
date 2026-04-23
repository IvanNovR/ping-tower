package service

import (
	"context"

	"gorm.io/gorm"

	"ping-tower/internal/models"
	"ping-tower/internal/repository"
)

const (
	defaultAlertListLimit = 20
	maximumAlertListLimit = 100
)

// AlertService provides alert use-cases.
type AlertService struct {
	alertRepository *repository.AlertRepository
}

// NewAlertService creates alert service.
func NewAlertService(database *gorm.DB) *AlertService {
	return &AlertService{alertRepository: repository.NewAlertRepository(database)}
}

// List returns alerts visible for current user.
func (service *AlertService) List(context context.Context, userID string, role string, limit int, offset int) ([]models.Alert, error) {
	effectiveLimit, effectiveOffset := normalizeAlertPagination(limit, offset)
	if role == models.UserRoleAdmin {
		return service.alertRepository.ListAll(context, effectiveLimit, effectiveOffset)
	}

	return service.alertRepository.ListByOwner(context, userID, effectiveLimit, effectiveOffset)
}

func normalizeAlertPagination(limit int, offset int) (int, int) {
	effectiveLimit := limit
	if effectiveLimit <= 0 {
		effectiveLimit = defaultAlertListLimit
	}
	if effectiveLimit > maximumAlertListLimit {
		effectiveLimit = maximumAlertListLimit
	}

	effectiveOffset := offset
	if effectiveOffset < 0 {
		effectiveOffset = 0
	}

	return effectiveLimit, effectiveOffset
}
