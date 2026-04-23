package handlers

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	alertservice "ping-tower/internal/service/alert"
	authservice "ping-tower/internal/service/auth"
	targetservice "ping-tower/internal/service/target"
)

// Handler holds dependencies for HTTP handlers.
type Handler struct {
	logger        *slog.Logger
	alertService  *alertservice.Service
	authService   *authservice.Service
	targetService *targetservice.Service
}

// New creates a handler set with injected dependencies.
func New(
	logger *slog.Logger,
	alertService *alertservice.Service,
	authService *authservice.Service,
	targetService *targetservice.Service,
) *Handler {
	return &Handler{
		logger:        logger,
		alertService:  alertService,
		authService:   authService,
		targetService: targetService,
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
