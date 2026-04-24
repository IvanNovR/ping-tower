package telegram

import (
	"encoding/json"
	"fmt"
)

// OutboxMessage is a notification payload consumed by telegram-bot service.
type OutboxMessage struct {
	ChatID         int64  `json:"chat_id"`
	Event          string `json:"event,omitempty"`
	TargetID       string `json:"target_id,omitempty"`
	TargetName     string `json:"target_name,omitempty"`
	TargetURL      string `json:"target_url,omitempty"`
	Error          string `json:"error,omitempty"`
	StatusCode     int    `json:"status_code,omitempty"`
	ResponseTimeMS int    `json:"response_time_ms,omitempty"`
	Failures       int    `json:"failures,omitempty"`
	CheckedAt      string `json:"checked_at,omitempty"`
	Message        string `json:"message,omitempty"`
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
