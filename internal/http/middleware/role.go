package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"ping-tower/internal/models"
)

// RequireAdmin allows access only for users with admin role.
func RequireAdmin() gin.HandlerFunc {
	return func(context *gin.Context) {
		rawRole, exists := context.Get("role")
		if !exists {
			context.AbortWithStatusJSON(http.StatusForbidden, errorResponse{Error: "forbidden", Code: http.StatusForbidden})
			return
		}

		role, ok := rawRole.(string)
		if !ok || role != models.UserRoleAdmin {
			context.AbortWithStatusJSON(http.StatusForbidden, errorResponse{Error: "forbidden", Code: http.StatusForbidden})
			return
		}

		context.Next()
	}
}
