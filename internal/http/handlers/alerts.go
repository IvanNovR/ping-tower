package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// ListAlerts returns alert entries.
func (handler *Handler) ListAlerts(context *gin.Context) {
	userID, role, identityOK := extractIdentity(context)
	if !identityOK {
		writeError(context, http.StatusUnauthorized, "unauthorized")
		return
	}

	limit, offset, parseOK := parsePagination(context)
	if !parseOK {
		writeError(context, http.StatusBadRequest, "invalid pagination params")
		return
	}

	alerts, listErr := handler.alertService.List(context.Request.Context(), userID, role, limit, offset)
	if listErr != nil {
		handler.logger.Error("list alerts failed", "error", listErr, "user_id", userID, "role", role)
		writeError(context, http.StatusInternalServerError, "internal server error")
		return
	}

	context.JSON(http.StatusOK, alerts)
}
