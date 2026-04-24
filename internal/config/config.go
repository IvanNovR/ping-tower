package config

import (
	"fmt"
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

	defaultCheckerTargetSyncSec   = 30
	defaultAlerterEvaluateSec     = 15
	defaultAlerterCooldownSec     = 300
	defaultTelegramPollTimeoutSec = 30
	defaultTelegramLinkTTLSec     = 600
	defaultTelegramOutboxQueue    = "telegram:outbox"
)

// AppConfig stores runtime configuration for the API service.
type AppConfig struct {
	API      APIConfig
	Postgres PostgresConfig
	Redis    RedisConfig
	JWT      JWTConfig
	Checker  CheckerConfig
	Alerter  AlerterConfig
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

// CheckerConfig describes checker worker settings.
type CheckerConfig struct {
	TargetSyncSec int
}

// AlerterConfig describes alert worker settings.
type AlerterConfig struct {
	EvaluateIntervalSec int
	CooldownSec         int
}

// TelegramConfig describes Telegram notifier settings.
type TelegramConfig struct {
	Token           string
	BotUsername     string
	PollTimeoutSec  int
	LinkTokenTTLSec int
	OutboxQueue     string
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

	checkerConfig := CheckerConfig{
		TargetSyncSec: getIntWithDefault(configurationStore, "checker.target_sync_sec", defaultCheckerTargetSyncSec),
	}

	alerterConfig := AlerterConfig{
		EvaluateIntervalSec: getIntWithDefault(configurationStore, "alerter.evaluate_interval_sec", defaultAlerterEvaluateSec),
		CooldownSec:         getIntWithDefault(configurationStore, "alerter.cooldown_sec", defaultAlerterCooldownSec),
	}

	telegramConfig := TelegramConfig{
		Token:           configurationStore.String("telegram.token"),
		BotUsername:     strings.TrimSpace(configurationStore.String("telegram.bot_username")),
		PollTimeoutSec:  getIntWithDefault(configurationStore, "telegram.poll_timeout_sec", defaultTelegramPollTimeoutSec),
		LinkTokenTTLSec: getIntWithDefault(configurationStore, "telegram.link_token_ttl_sec", defaultTelegramLinkTTLSec),
		OutboxQueue:     getStringWithDefault(configurationStore, "telegram.outbox_queue", defaultTelegramOutboxQueue),
	}

	if validationErr := validateConfig(jwtConfig, checkerConfig, alerterConfig, telegramConfig); validationErr != nil {
		return nil, validationErr
	}

	return &AppConfig{
		API:      apiConfig,
		Postgres: postgresConfig,
		Redis:    redisConfig,
		JWT:      jwtConfig,
		Checker:  checkerConfig,
		Alerter:  alerterConfig,
		Telegram: telegramConfig,
	}, nil
}

func validateConfig(
	jwtConfig JWTConfig,
	checkerConfig CheckerConfig,
	alerterConfig AlerterConfig,
	telegramConfig TelegramConfig,
) error {
	if strings.TrimSpace(jwtConfig.Secret) == "" {
		return fmt.Errorf("jwt.secret is required")
	}

	if jwtConfig.AccessTTLSec <= 0 {
		return fmt.Errorf("jwt.access_ttl_sec must be greater than zero")
	}

	if jwtConfig.RefreshTTLSec <= 0 {
		return fmt.Errorf("jwt.refresh_ttl_sec must be greater than zero")
	}

	if checkerConfig.TargetSyncSec <= 0 {
		return fmt.Errorf("checker.target_sync_sec must be greater than zero")
	}

	if alerterConfig.EvaluateIntervalSec <= 0 {
		return fmt.Errorf("alerter.evaluate_interval_sec must be greater than zero")
	}

	if alerterConfig.CooldownSec <= 0 {
		return fmt.Errorf("alerter.cooldown_sec must be greater than zero")
	}

	if telegramConfig.PollTimeoutSec <= 0 {
		return fmt.Errorf("telegram.poll_timeout_sec must be greater than zero")
	}

	if telegramConfig.LinkTokenTTLSec <= 0 {
		return fmt.Errorf("telegram.link_token_ttl_sec must be greater than zero")
	}

	if strings.TrimSpace(telegramConfig.OutboxQueue) == "" {
		return fmt.Errorf("telegram.outbox_queue is required")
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
