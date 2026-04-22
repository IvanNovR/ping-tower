package db

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"ping-tower/internal/config"
)

const redisConnectTimeout = 5 * time.Second

// NewRedis opens a Redis connection, validates it with ping and returns client.
func NewRedis(redisConfig config.RedisConfig) (*redis.Client, error) {
	redisAddress := fmt.Sprintf("%s:%d", redisConfig.Host, redisConfig.Port)
	redisClient := redis.NewClient(&redis.Options{
		Addr:     redisAddress,
		Password: redisConfig.Password,
		DB:       redisConfig.DB,
	})

	pingContext, cancelPing := context.WithTimeout(context.Background(), redisConnectTimeout)
	defer cancelPing()

	if pingErr := redisClient.Ping(pingContext).Err(); pingErr != nil {
		return nil, fmt.Errorf("ping redis: %w", pingErr)
	}

	return redisClient, nil
}
