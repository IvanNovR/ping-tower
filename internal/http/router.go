package transporthttp

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	jwtmanager "ping-tower/internal/auth"
	"ping-tower/internal/http/handlers"
	"ping-tower/internal/http/middleware"
	"ping-tower/web"
)

// NewRouter builds all API routes and connects them with handlers.
func NewRouter(logger *slog.Logger, apiHandlers *handlers.Handler, tokenManager *jwtmanager.Manager) *gin.Engine {
	routerEngine := gin.New()
	routerEngine.Use(gin.Recovery())
	routerEngine.Use(gin.Logger())

	routerEngine.GET("/", func(context *gin.Context) {
		context.Data(http.StatusOK, "text/html; charset=utf-8", web.IndexHTML)
	})
	routerEngine.GET("/index.html", func(context *gin.Context) {
		context.Data(http.StatusOK, "text/html; charset=utf-8", web.IndexHTML)
	})
	routerEngine.GET("/login", func(context *gin.Context) {
		context.Data(http.StatusOK, "text/html; charset=utf-8", web.LoginHTML)
	})
	routerEngine.GET("/dashboard", func(context *gin.Context) {
		context.Data(http.StatusOK, "text/html; charset=utf-8", web.DashboardHTML)
	})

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
		protectedRoutes.POST("/user/telegram/unlink", apiHandlers.UnlinkTelegramAccount)
		protectedRoutes.POST("/user/password", apiHandlers.ChangeOwnPassword)

		targetRoutes := protectedRoutes.Group("/targets")
		{
			targetRoutes.POST("", apiHandlers.CreateTarget)
			targetRoutes.GET("", apiHandlers.ListTargets)
			targetRoutes.GET("/:id", apiHandlers.GetTargetByID)
			targetRoutes.PUT("/:id", apiHandlers.UpdateTarget)
			targetRoutes.DELETE("/:id", apiHandlers.DeleteTarget)
			targetRoutes.GET("/:id/stats", apiHandlers.GetTargetStats)
			targetRoutes.GET("/:id/checks", apiHandlers.GetTargetChecks)
		}

		protectedRoutes.GET("/alerts", apiHandlers.ListAlerts)
	}

	logger.Info("router initialized")
	return routerEngine
}
