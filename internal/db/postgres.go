package db

import (
	"fmt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"ping-tower/internal/config"
	"ping-tower/internal/models"
)

// NewPostgres opens a PostgreSQL connection and returns initialized GORM DB.
func NewPostgres(postgresConfig config.PostgresConfig) (*gorm.DB, error) {
	postgresDSN := fmt.Sprintf(
		"host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
		postgresConfig.Host,
		postgresConfig.Port,
		postgresConfig.User,
		postgresConfig.Password,
		postgresConfig.DBName,
		postgresConfig.SSLMode,
	)

	postgresDatabase, openErr := gorm.Open(postgres.Open(postgresDSN), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Warn),
	})
	if openErr != nil {
		return nil, fmt.Errorf("open postgres connection: %w", openErr)
	}

	return postgresDatabase, nil
}

// AutoMigrate creates or updates database schema for core domain models.
func AutoMigrate(postgresDatabase *gorm.DB) error {
	migrateErr := postgresDatabase.AutoMigrate(
		&models.User{},
		&models.Target{},
		&models.CheckResult{},
		&models.Alert{},
	)
	if migrateErr != nil {
		return fmt.Errorf("run automigrate: %w", migrateErr)
	}

	return nil
}
