package telegram

import (
	"encoding/json"
	"fmt"
)

// OutboxMessage is a notification payload consumed by telegram-bot service.
type OutboxMessage struct {
	ChatID  int64  `json:"chat_id"`
	Message string `json:"message"`
}

// EncodeOutboxMessage serializes outbox payload.
func EncodeOutboxMessage(outboxMessage OutboxMessage) (string, error) {
	jsonPayload, marshalErr := json.Marshal(outboxMessage)
	if marshalErr != nil {
		return "", fmt.Errorf("marshal outbox message: %w", marshalErr)
	}

	return string(jsonPayload), nil
}

// DecodeOutboxMessage deserializes outbox payload.
func DecodeOutboxMessage(rawPayload string) (*OutboxMessage, error) {
	var outboxMessage OutboxMessage
	if unmarshalErr := json.Unmarshal([]byte(rawPayload), &outboxMessage); unmarshalErr != nil {
		return nil, fmt.Errorf("unmarshal outbox message: %w", unmarshalErr)
	}

	return &outboxMessage, nil
}
