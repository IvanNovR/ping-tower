package alert

import (
	"context"

	"gorm.io/gorm"

	"ping-tower/internal/models"
	"ping-tower/internal/repository"
)

const (
	defaultListLimit = 20
	maximumListLimit = 100
)

// Service provides alert use-cases.
type Service struct {
	alertRepository *repository.AlertRepository
}

// NewService creates alert service.
func NewService(database *gorm.DB) *Service {
	return &Service{alertRepository: repository.NewAlertRepository(database)}
}

// List returns alerts visible for current user.
func (service *Service) List(context context.Context, userID string, role string, limit int, offset int) ([]models.Alert, error) {
	effectiveLimit, effectiveOffset := normalizePagination(limit, offset)
	if role == models.UserRoleAdmin {
		return service.alertRepository.ListAll(context, effectiveLimit, effectiveOffset)
	}

	return service.alertRepository.ListByOwner(context, userID, effectiveLimit, effectiveOffset)
}

func normalizePagination(limit int, offset int) (int, int) {
	effectiveLimit := limit
	if effectiveLimit <= 0 {
		effectiveLimit = defaultListLimit
	}
	if effectiveLimit > maximumListLimit {
		effectiveLimit = maximumListLimit
	}

	effectiveOffset := offset
	if effectiveOffset < 0 {
		effectiveOffset = 0
	}

	return effectiveLimit, effectiveOffset
}
