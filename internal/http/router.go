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
		userRoutes := apiV1Routes.Group("/user")
		{
			userRoutes.POST("/register", apiHandlers.UserRegister)
			userRoutes.POST("/login", apiHandlers.UserLogin)
			userRoutes.POST("/refresh", apiHandlers.UserRefresh)
			userRoutes.POST("/logout", middleware.RequireAccessToken(logger, tokenManager), apiHandlers.UserLogout)
		}

		protectedRoutes := apiV1Routes.Group("")
		protectedRoutes.Use(middleware.RequireAccessToken(logger, tokenManager))

		adminRoutes := protectedRoutes.Group("/admin")
		adminRoutes.Use(middleware.RequireAdmin())
		{
			adminRoutes.GET("/users", apiHandlers.SearchUsers)
			adminRoutes.PATCH("/users/:id", apiHandlers.AdminUpdateUser)
			adminRoutes.GET("/targets", apiHandlers.ListAllTargets)
		}

		protectedRoutes.GET("/users/:id", apiHandlers.GetUserByID)
		protectedRoutes.POST("/user/telegram/link", apiHandlers.CreateTelegramLinkToken)

		targetRoutes := protectedRoutes.Group("/targets")
		{
			targetRoutes.POST("", apiHandlers.CreateTarget)
			targetRoutes.GET("", apiHandlers.ListTargets)
			targetRoutes.GET("/:id", apiHandlers.GetTargetByID)
			targetRoutes.PUT("/:id", apiHandlers.UpdateTarget)
			targetRoutes.DELETE("/:id", apiHandlers.DeleteTarget)
			targetRoutes.GET("/:id/stats", apiHandlers.GetTargetStats)
		}

		protectedRoutes.GET("/alerts", apiHandlers.ListAlerts)
	}

	logger.Info("router initialized")
	return routerEngine
}
