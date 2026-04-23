package repository

import (
	"context"
	"fmt"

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
