package models

import "time"

// CheckResult stores the latest probe result for a target.
type CheckResult struct {
	ID             uint      `gorm:"primaryKey"`
	TargetID       string    `gorm:"type:uuid;index;not null"`
	StatusCode     int       `gorm:"not null"`
	ResponseTimeMS int       `gorm:"not null"`
	Success        bool      `gorm:"not null"`
	ErrorMsg       string    `gorm:"type:text"`
	CheckedAt      time.Time `gorm:"index;not null"`
}
