package handlers

import "github.com/gin-gonic/gin"

// ListAlerts returns alert entries.
func (handler *Handler) ListAlerts(context *gin.Context) {
	handler.logger.Info("list alerts endpoint called")
	writeNotImplemented(context, "list alerts")
}
