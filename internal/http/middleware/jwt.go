package middleware

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	jwtmanager "ping-tower/internal/auth"
)

type errorResponse struct {
	Error string `json:"error"`
	Code  int    `json:"code"`
}

// RequireAccessToken validates access token and injects user identity into gin.Context.
func RequireAccessToken(logger *slog.Logger, tokenManager *jwtmanager.Manager) gin.HandlerFunc {
	return func(context *gin.Context) {
		authorizationHeader := strings.TrimSpace(context.GetHeader("Authorization"))
		if !strings.HasPrefix(authorizationHeader, "Bearer ") {
			context.AbortWithStatusJSON(http.StatusUnauthorized, errorResponse{Error: "unauthorized", Code: http.StatusUnauthorized})
			return
		}

		accessToken := strings.TrimSpace(strings.TrimPrefix(authorizationHeader, "Bearer "))
		if accessToken == "" {
			context.AbortWithStatusJSON(http.StatusUnauthorized, errorResponse{Error: "unauthorized", Code: http.StatusUnauthorized})
			return
		}

		claims, claimsErr := tokenManager.ParseAndValidate(accessToken, jwtmanager.AccessTokenType)
		if claimsErr != nil {
			logger.Warn("invalid access token", "error", claimsErr)
			context.AbortWithStatusJSON(http.StatusUnauthorized, errorResponse{Error: "unauthorized", Code: http.StatusUnauthorized})
			return
		}

		context.Set("user_id", claims.UserID)
		context.Set("role", claims.Role)
		context.Next()
	}
}
