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
	ID               string     `gorm:"type:uuid;primaryKey" json:"id"`
	Email            string     `gorm:"type:text;uniqueIndex;not null" json:"email"`
	PasswordHash     string     `gorm:"type:text;not null" json:"password_hash"`
	Role             string     `gorm:"type:text;not null;default:user" json:"role"`
	TelegramChatID   *int64     `gorm:"uniqueIndex" json:"telegram_chat_id"`
	TelegramLinkedAt *time.Time `json:"telegram_linked_at"`
	CreatedAt        time.Time  `gorm:"not null" json:"created_at"`
}
