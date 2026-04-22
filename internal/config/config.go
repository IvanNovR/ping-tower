package config

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/knadh/koanf/providers/env"
	"github.com/knadh/koanf/v2"
)

const (
	defaultAPIPort       = 8080
	defaultPostgresPort  = 5432
	defaultPostgresSSL   = "disable"
	defaultRedisPort     = 6379
	defaultRedisDatabase = 0
	defaultJWTTTLSeconds = 86400
)

// AppConfig stores runtime configuration for the API service.
type AppConfig struct {
	API      APIConfig
	Postgres PostgresConfig
	Redis    RedisConfig
	JWT      JWTConfig
	Telegram TelegramConfig
}

// APIConfig describes API transport settings.
type APIConfig struct {
	Port int
}

// PostgresConfig describes PostgreSQL connection settings.
type PostgresConfig struct {
	Host     string
	Port     int
	User     string
	Password string
	DBName   string
	SSLMode  string
}

// RedisConfig describes Redis connection settings.
type RedisConfig struct {
	Host     string
	Port     int
	Password string
	DB       int
}

// JWTConfig describes JWT settings.
type JWTConfig struct {
	Secret        string
	AccessTTLSec  int
	RefreshTTLSec int
	Issuer        string
	Audience      string
}

// TelegramConfig describes Telegram notifier settings.
type TelegramConfig struct {
	Token  string
	ChatID int64
}

// Load reads configuration values from environment variables via koanf.
func Load() (*AppConfig, error) {
	configurationStore := koanf.New(".")

	loadErr := configurationStore.Load(env.Provider("", ".", func(environmentVariable string) string {
		return strings.ToLower(strings.ReplaceAll(environmentVariable, "__", "."))
	}), nil)
	if loadErr != nil {
		return nil, fmt.Errorf("load env config: %w", loadErr)
	}

	apiConfig := APIConfig{
		Port: configurationStore.Int("api.port"),
	}
	if apiConfig.Port == 0 {
		apiConfig.Port = defaultAPIPort
	}

	postgresConfig := PostgresConfig{
		Host:     getStringWithDefault(configurationStore, "postgres.host", "postgres"),
		Port:     getIntWithDefault(configurationStore, "postgres.port", defaultPostgresPort),
		User:     getStringWithDefault(configurationStore, "postgres.user", "pingtower"),
		Password: getStringWithDefault(configurationStore, "postgres.password", "pingtower"),
		DBName:   getStringWithDefault(configurationStore, "postgres.db_name", "pingtower"),
		SSLMode:  getStringWithDefault(configurationStore, "postgres.ssl_mode", defaultPostgresSSL),
	}

	redisConfig := RedisConfig{
		Host:     getStringWithDefault(configurationStore, "redis.host", "redis"),
		Port:     getIntWithDefault(configurationStore, "redis.port", defaultRedisPort),
		Password: configurationStore.String("redis.password"),
		DB:       getIntWithDefault(configurationStore, "redis.db", defaultRedisDatabase),
	}

	jwtConfig := JWTConfig{
		Secret:        configurationStore.String("jwt.secret"),
		AccessTTLSec:  getIntWithDefault(configurationStore, "jwt.access_ttl_sec", defaultJWTTTLSeconds),
		RefreshTTLSec: getIntWithDefault(configurationStore, "jwt.refresh_ttl_sec", defaultJWTTTLSeconds*7),
		Issuer:        getStringWithDefault(configurationStore, "jwt.issuer", "ping-tower"),
		Audience:      getStringWithDefault(configurationStore, "jwt.audience", "ping-tower-users"),
	}

	telegramChatID, chatIDErr := parseInt64(configurationStore.String("telegram.chat_id"))
	if chatIDErr != nil {
		return nil, fmt.Errorf("parse telegram.chat_id: %w", chatIDErr)
	}

	telegramConfig := TelegramConfig{
		Token:  configurationStore.String("telegram.token"),
		ChatID: telegramChatID,
	}

	if validationErr := validateConfig(jwtConfig); validationErr != nil {
		return nil, validationErr
	}

	return &AppConfig{
		API:      apiConfig,
		Postgres: postgresConfig,
		Redis:    redisConfig,
		JWT:      jwtConfig,
		Telegram: telegramConfig,
	}, nil
}

func validateConfig(jwtConfig JWTConfig) error {
	if strings.TrimSpace(jwtConfig.Secret) == "" {
		return fmt.Errorf("jwt.secret is required")
	}

	if jwtConfig.AccessTTLSec <= 0 {
		return fmt.Errorf("jwt.access_ttl_sec must be greater than zero")
	}

	if jwtConfig.RefreshTTLSec <= 0 {
		return fmt.Errorf("jwt.refresh_ttl_sec must be greater than zero")
	}

	return nil
}

func getStringWithDefault(configurationStore *koanf.Koanf, key string, defaultValue string) string {
	value := strings.TrimSpace(configurationStore.String(key))
	if value == "" {
		return defaultValue
	}

	return value
}

func getIntWithDefault(configurationStore *koanf.Koanf, key string, defaultValue int) int {
	value := configurationStore.Int(key)
	if value == 0 {
		return defaultValue
	}

	return value
}

func parseInt64(rawValue string) (int64, error) {
	trimmedValue := strings.TrimSpace(rawValue)
	if trimmedValue == "" {
		return 0, nil
	}

	parsedValue, parseErr := strconv.ParseInt(trimmedValue, 10, 64)
	if parseErr != nil {
		return 0, parseErr
	}

	return parsedValue, nil
}
