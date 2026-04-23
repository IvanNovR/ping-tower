package transporthttp

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	jwtmanager "ping-tower/internal/auth"
	"ping-tower/internal/http/handlers"
	"ping-tower/internal/http/middleware"
)

// NewRouter builds all API routes and connects them with handlers.
func NewRouter(logger *slog.Logger, apiHandlers *handlers.Handler, tokenManager *jwtmanager.Manager) *gin.Engine {
	routerEngine := gin.New()
	routerEngine.Use(gin.Recovery())
	routerEngine.Use(gin.Logger())

	routerEngine.GET("/health", apiHandlers.Health)

	apiV1Routes := routerEngine.Group("/api/v1")
	{
		authRoutes := apiV1Routes.Group("/auth")
		{
			authRoutes.POST("/register", apiHandlers.AuthRegister)
			authRoutes.POST("/login", apiHandlers.AuthLogin)
			authRoutes.POST("/refresh", apiHandlers.AuthRefresh)
			authRoutes.POST("/logout", middleware.RequireAccessToken(logger, tokenManager), apiHandlers.AuthLogout)
		}

		protectedRoutes := apiV1Routes.Group("")
		protectedRoutes.Use(middleware.RequireAccessToken(logger, tokenManager))

		adminRoutes := protectedRoutes.Group("/auth/admin")
		adminRoutes.Use(middleware.RequireAdmin())
		{
			adminRoutes.PATCH("/users/:id", apiHandlers.AdminUpdateUser)
		}

		targetRoutes := protectedRoutes.Group("/targets")
		{
			targetRoutes.POST("", apiHandlers.CreateTarget)
			targetRoutes.GET("", apiHandlers.ListTargets)
			targetRoutes.PUT("/:id", apiHandlers.UpdateTarget)
			targetRoutes.DELETE("/:id", apiHandlers.DeleteTarget)
			targetRoutes.GET("/:id/stats", apiHandlers.GetTargetStats)
		}

		protectedRoutes.GET("/alerts", apiHandlers.ListAlerts)
	}

	logger.Info("router initialized")
	return routerEngine
}
