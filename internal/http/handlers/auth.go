package handlers

import (
	"errors"
	"net/http"
	"net/mail"
	"strings"

	"github.com/gin-gonic/gin"

	authservice "ping-tower/internal/service/auth"
)

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type registerRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type adminUpdateUserRequest struct {
	Password *string `json:"password"`
	Role     *string `json:"role"`
}

// AuthRegister handles new user registration.
func (handler *Handler) AuthRegister(context *gin.Context) {
	var request registerRequest
	if bindErr := context.ShouldBindJSON(&request); bindErr != nil {
		writeError(context, http.StatusBadRequest, "invalid request body")
		return
	}

	requestEmail := strings.TrimSpace(request.Email)
	requestPassword := strings.TrimSpace(request.Password)
	if requestEmail == "" || requestPassword == "" {
		writeError(context, http.StatusBadRequest, "email and password are required")
		return
	}

	if _, emailErr := mail.ParseAddress(requestEmail); emailErr != nil {
		writeError(context, http.StatusBadRequest, "invalid email")
		return
	}

	tokenPair, registerErr := handler.authService.Register(context.Request.Context(), requestEmail, requestPassword)
	if registerErr != nil {
		if errors.Is(registerErr, authservice.ErrUserAlreadyExists) {
			writeError(context, http.StatusBadRequest, "user already exists")
			return
		}

		if errors.Is(registerErr, authservice.ErrWeakPassword) {
			writeError(context, http.StatusBadRequest, "password must be at least 8 characters")
			return
		}

		handler.logger.Error("auth register failed", "error", registerErr)
		writeError(context, http.StatusInternalServerError, "internal server error")
		return
	}

	context.JSON(http.StatusOK, tokenPair)
}

// AuthLogin handles user sign-in.
func (handler *Handler) AuthLogin(context *gin.Context) {
	var request loginRequest
	if bindErr := context.ShouldBindJSON(&request); bindErr != nil {
		writeError(context, http.StatusBadRequest, "invalid request body")
		return
	}

	requestEmail := strings.TrimSpace(request.Email)
	requestPassword := strings.TrimSpace(request.Password)
	if requestEmail == "" || requestPassword == "" {
		writeError(context, http.StatusBadRequest, "email and password are required")
		return
	}

	if _, emailErr := mail.ParseAddress(requestEmail); emailErr != nil {
		writeError(context, http.StatusBadRequest, "invalid email")
		return
	}

	tokenPair, loginErr := handler.authService.Login(context.Request.Context(), requestEmail, requestPassword)
	if loginErr != nil {
		if errors.Is(loginErr, authservice.ErrInvalidCredentials) {
			writeError(context, http.StatusUnauthorized, "unauthorized")
			return
		}

		handler.logger.Error("auth login failed", "error", loginErr)
		writeError(context, http.StatusInternalServerError, "internal server error")
		return
	}

	context.JSON(http.StatusOK, tokenPair)
}

// AuthRefresh handles token refresh.
func (handler *Handler) AuthRefresh(context *gin.Context) {
	var request refreshRequest
	if bindErr := context.ShouldBindJSON(&request); bindErr != nil {
		writeError(context, http.StatusBadRequest, "invalid request body")
		return
	}

	requestRefreshToken := strings.TrimSpace(request.RefreshToken)
	if requestRefreshToken == "" {
		writeError(context, http.StatusBadRequest, "refresh_token is required")
		return
	}

	tokenPair, refreshErr := handler.authService.Refresh(context.Request.Context(), requestRefreshToken)
	if refreshErr != nil {
		if errors.Is(refreshErr, authservice.ErrInvalidRefreshToken) {
			writeError(context, http.StatusUnauthorized, "unauthorized")
			return
		}

		handler.logger.Error("auth refresh failed", "error", refreshErr)
		writeError(context, http.StatusInternalServerError, "internal server error")
		return
	}

	context.JSON(http.StatusOK, tokenPair)
}

// AuthLogout handles token revocation.
func (handler *Handler) AuthLogout(context *gin.Context) {
	var request refreshRequest
	if bindErr := context.ShouldBindJSON(&request); bindErr != nil {
		writeError(context, http.StatusBadRequest, "invalid request body")
		return
	}

	requestRefreshToken := strings.TrimSpace(request.RefreshToken)
	if requestRefreshToken == "" {
		writeError(context, http.StatusBadRequest, "refresh_token is required")
		return
	}

	rawUserID, exists := context.Get("user_id")
	if !exists {
		writeError(context, http.StatusUnauthorized, "unauthorized")
		return
	}

	userID, ok := rawUserID.(string)
	if !ok || strings.TrimSpace(userID) == "" {
		writeError(context, http.StatusUnauthorized, "unauthorized")
		return
	}

	logoutErr := handler.authService.Logout(context.Request.Context(), userID, requestRefreshToken)
	if logoutErr != nil {
		if errors.Is(logoutErr, authservice.ErrInvalidRefreshToken) {
			writeError(context, http.StatusUnauthorized, "unauthorized")
			return
		}

		handler.logger.Error("auth logout failed", "error", logoutErr)
		writeError(context, http.StatusInternalServerError, "internal server error")
		return
	}

	context.JSON(http.StatusOK, gin.H{"status": "ok"})
}

// AdminUpdateUser updates password and/or role for target user.
func (handler *Handler) AdminUpdateUser(context *gin.Context) {
	targetUserID := strings.TrimSpace(context.Param("id"))
	if targetUserID == "" {
		writeError(context, http.StatusBadRequest, "user id is required")
		return
	}

	var request adminUpdateUserRequest
	if bindErr := context.ShouldBindJSON(&request); bindErr != nil {
		writeError(context, http.StatusBadRequest, "invalid request body")
		return
	}

	if request.Password == nil && request.Role == nil {
		writeError(context, http.StatusBadRequest, "at least one field is required: password or role")
		return
	}

	adminUpdateInput := authservice.AdminUserUpdateInput{}
	if request.Password != nil {
		trimmedPassword := strings.TrimSpace(*request.Password)
		if trimmedPassword == "" {
			writeError(context, http.StatusBadRequest, "password cannot be empty")
			return
		}
		adminUpdateInput.Password = &trimmedPassword
	}

	if request.Role != nil {
		trimmedRole := strings.TrimSpace(*request.Role)
		if trimmedRole == "" {
			writeError(context, http.StatusBadRequest, "role cannot be empty")
			return
		}
		adminUpdateInput.Role = &trimmedRole
	}

	updateErr := handler.authService.UpdateUserByAdmin(context.Request.Context(), targetUserID, adminUpdateInput)
	if updateErr != nil {
		if errors.Is(updateErr, authservice.ErrWeakPassword) {
			writeError(context, http.StatusBadRequest, "password must be at least 8 characters")
			return
		}

		if errors.Is(updateErr, authservice.ErrInvalidRole) {
			writeError(context, http.StatusBadRequest, "role must be user or admin")
			return
		}

		if errors.Is(updateErr, authservice.ErrEmptyUserUpdate) {
			writeError(context, http.StatusBadRequest, "at least one field is required: password or role")
			return
		}

		if errors.Is(updateErr, authservice.ErrUserNotFound) {
			writeError(context, http.StatusNotFound, "user not found")
			return
		}

		handler.logger.Error("admin update user failed", "error", updateErr, "target_user_id", targetUserID)
		writeError(context, http.StatusInternalServerError, "internal server error")
		return
	}

	context.JSON(http.StatusOK, gin.H{"status": "ok"})
}
