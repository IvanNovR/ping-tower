package repository

import (
	"context"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"ping-tower/internal/models"
)

// UserRepository provides user read operations required by auth flow.
type UserRepository struct {
	database *gorm.DB
}

// NewUserRepository creates a user repository.
func NewUserRepository(database *gorm.DB) *UserRepository {
	return &UserRepository{database: database}
}

// FindByEmail finds a user by email.
func (repository *UserRepository) FindByEmail(context context.Context, email string) (*models.User, error) {
	var user models.User
	queryErr := repository.database.WithContext(context).Where("email = ?", email).First(&user).Error
	if queryErr != nil {
		return nil, fmt.Errorf("find user by email: %w", queryErr)
	}

	return &user, nil
}

// FindByID finds a user by id.
func (repository *UserRepository) FindByID(context context.Context, userID string) (*models.User, error) {
	var user models.User
	queryErr := repository.database.WithContext(context).Where("id = ?", userID).First(&user).Error
	if queryErr != nil {
		return nil, fmt.Errorf("find user by id: %w", queryErr)
	}

	return &user, nil
}

// Create inserts a new user.
func (repository *UserRepository) Create(context context.Context, user *models.User) error {
	createErr := repository.database.WithContext(context).Create(user).Error
	if createErr != nil {
		return fmt.Errorf("create user: %w", createErr)
	}

	return nil
}

// UpdateAuthFields updates password hash and/or role for a user.
func (repository *UserRepository) UpdateAuthFields(
	context context.Context,
	userID string,
	passwordHash *string,
	role *string,
) error {
	updates := map[string]interface{}{}
	if passwordHash != nil {
		updates["password_hash"] = *passwordHash
	}
	if role != nil {
		updates["role"] = *role
	}

	result := repository.database.WithContext(context).Model(&models.User{}).Where("id = ?", userID).Updates(updates)
	if result.Error != nil {
		return fmt.Errorf("update user auth fields: %w", result.Error)
	}

	if result.RowsAffected == 0 {
		return fmt.Errorf("update user auth fields: %w", gorm.ErrRecordNotFound)
	}

	return nil
}

// ListWithFilters returns users filtered by role/email with pagination.
func (repository *UserRepository) ListWithFilters(
	context context.Context,
	role string,
	emailContains string,
	limit int,
	offset int,
) ([]models.User, error) {
	queryBuilder := repository.database.WithContext(context).Model(&models.User{})

	if strings.TrimSpace(role) != "" {
		queryBuilder = queryBuilder.Where("role = ?", strings.TrimSpace(role))
	}

	if strings.TrimSpace(emailContains) != "" {
		queryBuilder = queryBuilder.Where("email ILIKE ?", "%"+strings.TrimSpace(emailContains)+"%")
	}

	var users []models.User
	queryErr := queryBuilder.
		Order("created_at DESC").
		Limit(limit).
		Offset(offset).
		Find(&users).Error
	if queryErr != nil {
		return nil, fmt.Errorf("list users with filters: %w", queryErr)
	}

	return users, nil
}

// UpdateTelegramBinding binds Telegram chat to a user account.
func (repository *UserRepository) UpdateTelegramBinding(
	context context.Context,
	userID string,
	telegramChatID int64,
	linkedAt time.Time,
) error {
	result := repository.database.WithContext(context).
		Model(&models.User{}).
		Where("id = ?", userID).
		Updates(map[string]interface{}{
			"telegram_chat_id":   telegramChatID,
			"telegram_linked_at": linkedAt,
		})
	if result.Error != nil {
		return fmt.Errorf("update telegram binding: %w", result.Error)
	}

	if result.RowsAffected == 0 {
		return fmt.Errorf("update telegram binding: %w", gorm.ErrRecordNotFound)
	}

	return nil
}

// UnlinkTelegramBinding removes Telegram chat binding from a user account.
func (repository *UserRepository) UnlinkTelegramBinding(context context.Context, userID string) error {
	result := repository.database.WithContext(context).
		Model(&models.User{}).
		Where("id = ?", userID).
		Updates(map[string]interface{}{
			"telegram_chat_id":   nil,
			"telegram_linked_at": nil,
		})
	if result.Error != nil {
		return fmt.Errorf("unlink telegram binding: %w", result.Error)
	}

	if result.RowsAffected == 0 {
		return fmt.Errorf("unlink telegram binding: %w", gorm.ErrRecordNotFound)
	}

	return nil
}
