package handlers

import "github.com/gin-gonic/gin"

// CreateTarget handles target creation.
func (handler *Handler) CreateTarget(context *gin.Context) {
	handler.logger.Info("create target endpoint called")
	writeNotImplemented(context, "create target")
}

// ListTargets returns monitoring targets.
func (handler *Handler) ListTargets(context *gin.Context) {
	handler.logger.Info("list targets endpoint called")
	writeNotImplemented(context, "list targets")
}

// GetTargetStats returns target statistics.
func (handler *Handler) GetTargetStats(context *gin.Context) {
	handler.logger.Info("get target stats endpoint called")
	writeNotImplemented(context, "get target stats")
}
