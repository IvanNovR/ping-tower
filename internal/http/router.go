package transporthttp

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	"ping-tower/internal/http/handlers"
)

// NewRouter builds all API routes and connects them with handlers.
func NewRouter(logger *slog.Logger, apiHandlers *handlers.Handler) *gin.Engine {
	routerEngine := gin.New()
	routerEngine.Use(gin.Recovery())
	routerEngine.Use(gin.Logger())

	routerEngine.GET("/health", apiHandlers.Health)

	apiV1Routes := routerEngine.Group("/api/v1")
	{
		authRoutes := apiV1Routes.Group("/auth")
		{
			authRoutes.POST("/login", apiHandlers.AuthLogin)
			authRoutes.POST("/refresh", apiHandlers.AuthRefresh)
			authRoutes.POST("/logout", apiHandlers.AuthLogout)
		}

		targetRoutes := apiV1Routes.Group("/targets")
		{
			targetRoutes.POST("", apiHandlers.CreateTarget)
			targetRoutes.GET("", apiHandlers.ListTargets)
			targetRoutes.GET("/:id/stats", apiHandlers.GetTargetStats)
		}

		apiV1Routes.GET("/alerts", apiHandlers.ListAlerts)
	}

	logger.Info("router initialized")
	return routerEngine
}
