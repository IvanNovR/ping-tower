package handlers

import "github.com/gin-gonic/gin"

// AuthLogin handles user sign-in.
func (handler *Handler) AuthLogin(context *gin.Context) {
	handler.logger.Info("auth login endpoint called")
	writeNotImplemented(context, "auth login")
}

// AuthRefresh handles token refresh.
func (handler *Handler) AuthRefresh(context *gin.Context) {
	handler.logger.Info("auth refresh endpoint called")
	writeNotImplemented(context, "auth refresh")
}

// AuthLogout handles token revocation.
func (handler *Handler) AuthLogout(context *gin.Context) {
	handler.logger.Info("auth logout endpoint called")
	writeNotImplemented(context, "auth logout")
}
