package models

import "time"

// Target describes an endpoint that should be monitored.
type Target struct {
	ID          string    `gorm:"type:uuid;primaryKey"`
	OwnerID     string    `gorm:"type:uuid;index;not null"`
	Name        string    `gorm:"type:text;not null"`
	URL         string    `gorm:"type:text;not null"`
	Method      string    `gorm:"type:text;not null;default:GET"`
	IntervalSec int       `gorm:"not null"`
	TimeoutSec  int       `gorm:"not null"`
	IsActive    bool      `gorm:"not null;default:true"`
	CreatedAt   time.Time `gorm:"not null"`
	UpdatedAt   time.Time `gorm:"not null"`
}
