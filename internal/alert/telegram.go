package alert

import (
	"context"
	"fmt"

	"github.com/redis/go-redis/v9"

	"ping-tower/internal/telegram"
)

// OutboxPublisher pushes notifications into Redis queue consumed by telegram-bot service.
type OutboxPublisher struct {
	redisClient *redis.Client
	queueKey    string
}

// NewOutboxPublisher creates Redis publisher for Telegram messages.
func NewOutboxPublisher(redisClient *redis.Client, queueKey string) *OutboxPublisher {
	return &OutboxPublisher{redisClient: redisClient, queueKey: queueKey}
}

// Publish enqueues a Telegram notification payload.
func (publisher *OutboxPublisher) Publish(context context.Context, outboxMessage telegram.OutboxMessage) error {
	payload, encodeErr := telegram.EncodeOutboxMessage(outboxMessage)
	if encodeErr != nil {
		return fmt.Errorf("encode outbox payload: %w", encodeErr)
	}

	if pushErr := publisher.redisClient.RPush(context, publisher.queueKey, payload).Err(); pushErr != nil {
		return fmt.Errorf("rpush outbox payload: %w", pushErr)
	}

	return nil
}
