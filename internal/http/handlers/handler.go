package handlers

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
)

// Handler holds dependencies for HTTP handlers.
type Handler struct {
	logger *slog.Logger
}

// New creates a handler set with injected dependencies.
func New(logger *slog.Logger) *Handler {
	return &Handler{logger: logger}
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
