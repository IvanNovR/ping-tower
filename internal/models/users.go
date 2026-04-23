package models

import "time"

const (
	// UserRoleUser defines a regular user role.
	UserRoleUser = "user"
	// UserRoleAdmin defines an administrator role.
	UserRoleAdmin = "admin"
)

// User stores authentication and authorization data.
type User struct {
	ID               string `gorm:"type:uuid;primaryKey"`
	Email            string `gorm:"type:text;uniqueIndex;not null"`
	PasswordHash     string `gorm:"type:text;not null"`
	Role             string `gorm:"type:text;not null;default:user"`
	TelegramChatID   *int64 `gorm:"uniqueIndex"`
	TelegramLinkedAt *time.Time
	CreatedAt        time.Time `gorm:"not null"`
}
