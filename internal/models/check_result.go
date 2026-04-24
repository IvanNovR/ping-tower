package models

import "time"

// CheckResult stores the latest probe result for a target.
type CheckResult struct {
	ID             uint      `gorm:"primaryKey" json:"id"`
	TargetID       string    `gorm:"type:uuid;index;not null" json:"target_id"`
	StatusCode     int       `gorm:"not null" json:"status_code"`
	ResponseTimeMS int       `gorm:"not null" json:"response_time_ms"`
	Success        bool      `gorm:"not null" json:"success"`
	ErrorMsg       string    `gorm:"type:text" json:"error_msg"`
	CheckedAt      time.Time `gorm:"index;not null" json:"checked_at"`
}
