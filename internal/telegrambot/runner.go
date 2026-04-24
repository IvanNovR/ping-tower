package telegrambot

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"ping-tower/internal/telegram"
)

const (
	defaultOutboxPopTimeout = 5 * time.Second
)

// UserRepository defines user operations used by telegram bot.
type UserRepository interface {
	UpdateTelegramBinding(context.Context, string, int64, time.Time) error
}

// Runner processes Telegram updates and sends queued notifications.
type Runner struct {
	logger          *slog.Logger
	redisClient     *redis.Client
	userRepository  UserRepository
	botAPI          *tgbotapi.BotAPI
	outboxQueue     string
	pollTimeoutSec  int
	outboxPopTimout time.Duration
}

// NewRunner creates telegram bot runtime.
func NewRunner(
	logger *slog.Logger,
	redisClient *redis.Client,
	userRepository UserRepository,
	botToken string,
	outboxQueue string,
	pollTimeoutSec int,
) (*Runner, error) {
	botAPI, botErr := tgbotapi.NewBotAPI(strings.TrimSpace(botToken))
	if botErr != nil {
		return nil, fmt.Errorf("init telegram bot api: %w", botErr)
	}

	return &Runner{
		logger:          logger,
		redisClient:     redisClient,
		userRepository:  userRepository,
		botAPI:          botAPI,
		outboxQueue:     outboxQueue,
		pollTimeoutSec:  pollTimeoutSec,
		outboxPopTimout: defaultOutboxPopTimeout,
	}, nil
}

// Run starts updates polling and Redis outbox delivery loop.
func (runner *Runner) Run(ctx context.Context) error {
	updatesConfig := tgbotapi.NewUpdate(0)
	updatesConfig.Timeout = runner.pollTimeoutSec

	updatesChannel := runner.botAPI.GetUpdatesChan(updatesConfig)

	outboxErrorChannel := make(chan error, 1)
	go func() {
		outboxErrorChannel <- runner.consumeOutbox(ctx)
	}()

	for {
		select {
		case <-ctx.Done():
			return nil
		case outboxErr := <-outboxErrorChannel:
			if outboxErr != nil && !errors.Is(outboxErr, context.Canceled) {
				return fmt.Errorf("consume outbox: %w", outboxErr)
			}
			return nil
		case update := <-updatesChannel:
			runner.handleUpdate(ctx, update)
		}
	}
}

func (runner *Runner) handleUpdate(ctx context.Context, update tgbotapi.Update) {
	if update.Message == nil || update.Message.Chat == nil {
		return
	}

	incomingText := strings.TrimSpace(update.Message.Text)
	if incomingText == "" {
		return
	}

	if strings.HasPrefix(incomingText, "/start") {
		runner.handleStartCommand(ctx, update.Message.Chat.ID, incomingText)
		return
	}

	if strings.HasPrefix(incomingText, "/link") {
		runner.handleLinkCommand(ctx, update.Message.Chat.ID, incomingText)
		return
	}
}

func (runner *Runner) handleLinkCommand(ctx context.Context, chatID int64, incomingText string) {
	commandParts := strings.Fields(incomingText)
	if len(commandParts) != 2 {
		runner.reply(chatID, "Invalid format. Use: /link <token>")
		return
	}

	linkToken := strings.TrimSpace(commandParts[1])
	if linkToken == "" {
		runner.reply(chatID, "Invalid token.")
		return
	}

	runner.bindByToken(ctx, chatID, linkToken)
}

func (runner *Runner) handleStartCommand(ctx context.Context, chatID int64, incomingText string) {
	commandParts := strings.Fields(incomingText)
	if len(commandParts) < 2 {
		runner.reply(chatID, "Use your personal link from ping-tower WEB UI to bind account.")
		return
	}

	startToken := strings.TrimSpace(commandParts[1])
	if startToken == "" {
		runner.reply(chatID, "Invalid token.")
		return
	}

	runner.bindByToken(ctx, chatID, startToken)
}

func (runner *Runner) bindByToken(ctx context.Context, chatID int64, linkToken string) {
	redisKey := telegram.BuildLinkTokenKey(linkToken)
	userID, getDeleteErr := runner.redisClient.GetDel(ctx, redisKey).Result()
	if getDeleteErr != nil {
		if errors.Is(getDeleteErr, redis.Nil) {
			runner.reply(chatID, "Token is invalid or expired.")
			return
		}

		runner.logger.Error("failed to resolve telegram link token", "error", getDeleteErr)
		runner.reply(chatID, "Linking failed. Try again later.")
		return
	}

	updateErr := runner.userRepository.UpdateTelegramBinding(ctx, userID, chatID, time.Now().UTC())
	if updateErr != nil {
		var postgresError *pgconn.PgError
		if errors.As(updateErr, &postgresError) && postgresError.Code == "23505" {
			runner.reply(chatID, "This Telegram account is already linked to another user.")
			return
		}

		if errors.Is(updateErr, gorm.ErrRecordNotFound) {
			runner.reply(chatID, "User is not found.")
			return
		}

		runner.logger.Error("failed to update telegram binding", "error", updateErr, "user_id", userID)
		runner.reply(chatID, "Linking failed. Try again later.")
		return
	}

	runner.reply(chatID, "Telegram account linked successfully. Alerts will be delivered here.")
}

func (runner *Runner) consumeOutbox(ctx context.Context) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		default:
		}

		queueResult, popErr := runner.redisClient.BRPop(ctx, runner.outboxPopTimout, runner.outboxQueue).Result()
		if popErr != nil {
			if errors.Is(popErr, redis.Nil) || errors.Is(popErr, context.Canceled) {
				continue
			}
			return popErr
		}

		if len(queueResult) != 2 {
			continue
		}

		outboxMessage, decodeErr := telegram.DecodeOutboxMessage(queueResult[1])
		if decodeErr != nil {
			runner.logger.Error("failed to decode outbox message", "error", decodeErr)
			continue
		}

		if outboxMessage.ChatID == 0 {
			continue
		}

		formattedMessage := formatOutboxMessage(*outboxMessage)
		if strings.TrimSpace(formattedMessage) == "" {
			continue
		}

		runner.reply(outboxMessage.ChatID, formattedMessage)
	}
}

func formatOutboxMessage(outboxMessage telegram.OutboxMessage) string {
	if strings.TrimSpace(outboxMessage.Event) == "" {
		return strings.TrimSpace(outboxMessage.Message)
	}

	formattedTime := formatNotificationTime(outboxMessage.CheckedAt)

	switch outboxMessage.Event {
	case "alert_firing":
		return fmt.Sprintf(
			"ALERT: target is down\nName: %s\nURL: %s\nError: %s\nFailures: %d\nTime: %s",
			safeNotificationValue(outboxMessage.TargetName, outboxMessage.TargetID),
			safeNotificationValue(outboxMessage.TargetURL, "-"),
			safeNotificationValue(outboxMessage.Error, "unknown"),
			outboxMessage.Failures,
			formattedTime,
		)
	case "alert_resolved":
		return fmt.Sprintf(
			"RESOLVED: target recovered\nName: %s\nURL: %s\nStatus: %d\nResponse: %dms\nTime: %s",
			safeNotificationValue(outboxMessage.TargetName, outboxMessage.TargetID),
			safeNotificationValue(outboxMessage.TargetURL, "-"),
			outboxMessage.StatusCode,
			outboxMessage.ResponseTimeMS,
			formattedTime,
		)
	default:
		return strings.TrimSpace(outboxMessage.Message)
	}
}

func formatNotificationTime(rawTime string) string {
	parsedTime, parseErr := time.Parse(time.RFC3339, strings.TrimSpace(rawTime))
	if parseErr != nil {
		return "unknown"
	}

	return parsedTime.Local().Format("15:04 02.01.06")
}

func safeNotificationValue(value string, fallback string) string {
	trimmedValue := strings.TrimSpace(value)
	if trimmedValue == "" {
		return fallback
	}

	return trimmedValue
}

func (runner *Runner) reply(chatID int64, text string) {
	message := tgbotapi.NewMessage(chatID, text)
	if _, sendErr := runner.botAPI.Send(message); sendErr != nil {
		runner.logger.Error("telegram send failed", "chat_id", chatID, "error", sendErr)
	}
}
