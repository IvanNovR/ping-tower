package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// Health checks API availability.
func (handler *Handler) Health(context *gin.Context) {
	context.JSON(http.StatusOK, gin.H{"status": "ok"})
}
