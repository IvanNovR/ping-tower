package models

import "time"

// Target describes an endpoint that should be monitored.
type Target struct {
	ID             string            `gorm:"type:uuid;primaryKey" json:"id"`
	OwnerID        string            `gorm:"type:uuid;index;not null" json:"owner_id"`
	Name           string            `gorm:"type:text;not null" json:"name"`
	URL            string            `gorm:"type:text;not null" json:"url"`
	ProbeType      string            `gorm:"type:text;not null;default:http" json:"probe_type"`
	Method         string            `gorm:"type:text;not null;default:GET" json:"method"`
	RequestHeaders map[string]string `gorm:"type:jsonb;serializer:json;not null;default:'{}'" json:"request_headers"`
	IntervalSec    int               `gorm:"not null" json:"interval_sec"`
	TimeoutSec     int               `gorm:"not null" json:"timeout_sec"`
	IsActive       bool              `gorm:"not null;default:true" json:"is_active"`
	CreatedAt      time.Time         `gorm:"not null" json:"created_at"`
	UpdatedAt      time.Time         `gorm:"not null" json:"updated_at"`
}
