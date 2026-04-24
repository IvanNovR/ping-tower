package handlers

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"ping-tower/internal/service"
)

// Handler holds dependencies for HTTP handlers.
type Handler struct {
	logger              *slog.Logger
	alertService        *service.AlertService
	userService         *service.UserService
	targetService       *service.TargetService
	telegramBotUsername string
}

// New creates a handler set with injected dependencies.
func New(
	logger *slog.Logger,
	alertService *service.AlertService,
	userService *service.UserService,
	targetService *service.TargetService,
	telegramBotUsername string,
) *Handler {
	return &Handler{
		logger:              logger,
		alertService:        alertService,
		userService:         userService,
		targetService:       targetService,
		telegramBotUsername: telegramBotUsername,
	}
}

type errorResponse struct {
	Error string `json:"error"`
	Code  int    `json:"code"`
}

func writeError(context *gin.Context, statusCode int, message string) {
	context.JSON(statusCode, errorResponse{Error: message, Code: statusCode})
}

func writeNotImplemented(context *gin.Context, operationName string) {
	writeError(context, http.StatusNotImplemented, operationName+" is not implemented")
}
