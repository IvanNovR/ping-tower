package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"strings"

	"github.com/gin-gonic/gin"

	"ping-tower/internal/models"
	"ping-tower/internal/service"
)

type userResponse struct {
	ID             string `json:"id"`
	Email          string `json:"email"`
	Role           string `json:"role"`
	TelegramLinked bool   `json:"telegram_linked"`
	CreatedAt      string `json:"created_at"`
}

type telegramLinkTokenResponse struct {
	LinkToken    string `json:"link_token"`
	LinkURL      string `json:"link_url"`
	ExpiresInSec int    `json:"expires_in_sec"`
}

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

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

type adminUpdateUserRequest struct {
	Password *string `json:"password"`
	Role     *string `json:"role"`
}

// UserRegister handles new user registration.
func (handler *Handler) UserRegister(context *gin.Context) {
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

	tokenPair, registerErr := handler.userService.Register(context.Request.Context(), requestEmail, requestPassword)
	if registerErr != nil {
		if errors.Is(registerErr, service.ErrUserAlreadyExists) {
			writeError(context, http.StatusBadRequest, "user already exists")
			return
		}

		if errors.Is(registerErr, service.ErrWeakPassword) {
			writeError(context, http.StatusBadRequest, "password must be at least 8 characters")
			return
		}

		handler.logger.Error("auth register failed", "error", registerErr)
		writeError(context, http.StatusInternalServerError, "internal server error")
		return
	}

	context.JSON(http.StatusOK, tokenPair)
}

// UserLogin handles user sign-in.
func (handler *Handler) UserLogin(context *gin.Context) {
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

	tokenPair, loginErr := handler.userService.Login(context.Request.Context(), requestEmail, requestPassword)
	if loginErr != nil {
		if errors.Is(loginErr, service.ErrInvalidCredentials) {
			writeError(context, http.StatusUnauthorized, "unauthorized")
			return
		}

		handler.logger.Error("auth login failed", "error", loginErr)
		writeError(context, http.StatusInternalServerError, "internal server error")
		return
	}

	context.JSON(http.StatusOK, tokenPair)
}

// UserRefresh handles token refresh.
func (handler *Handler) UserRefresh(context *gin.Context) {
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

	tokenPair, refreshErr := handler.userService.Refresh(context.Request.Context(), requestRefreshToken)
	if refreshErr != nil {
		if errors.Is(refreshErr, service.ErrInvalidRefreshToken) {
			writeError(context, http.StatusUnauthorized, "unauthorized")
			return
		}

		handler.logger.Error("auth refresh failed", "error", refreshErr)
		writeError(context, http.StatusInternalServerError, "internal server error")
		return
	}

	context.JSON(http.StatusOK, tokenPair)
}

// UserLogout handles token revocation.
func (handler *Handler) UserLogout(context *gin.Context) {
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

	logoutErr := handler.userService.Logout(context.Request.Context(), userID, requestRefreshToken)
	if logoutErr != nil {
		if errors.Is(logoutErr, service.ErrInvalidRefreshToken) {
			writeError(context, http.StatusUnauthorized, "unauthorized")
			return
		}

		handler.logger.Error("auth logout failed", "error", logoutErr)
		writeError(context, http.StatusInternalServerError, "internal server error")
		return
	}

	context.JSON(http.StatusOK, gin.H{"status": "ok"})
}

// ChangeOwnPassword updates password for current authenticated user.
func (handler *Handler) ChangeOwnPassword(context *gin.Context) {
	userID, _, identityOK := extractIdentity(context)
	if !identityOK {
		writeError(context, http.StatusUnauthorized, "unauthorized")
		return
	}

	var request changePasswordRequest
	if bindErr := context.ShouldBindJSON(&request); bindErr != nil {
		writeError(context, http.StatusBadRequest, "invalid request body")
		return
	}

	currentPassword := strings.TrimSpace(request.CurrentPassword)
	newPassword := strings.TrimSpace(request.NewPassword)
	if currentPassword == "" || newPassword == "" {
		writeError(context, http.StatusBadRequest, "current_password and new_password are required")
		return
	}

	changeErr := handler.userService.ChangeOwnPassword(context.Request.Context(), userID, currentPassword, newPassword)
	if changeErr != nil {
		if errors.Is(changeErr, service.ErrInvalidCurrentPassword) {
			writeError(context, http.StatusBadRequest, "current password is invalid")
			return
		}

		if errors.Is(changeErr, service.ErrWeakPassword) {
			writeError(context, http.StatusBadRequest, "password must be at least 8 characters")
			return
		}

		if errors.Is(changeErr, service.ErrUserNotFound) {
			writeError(context, http.StatusNotFound, "user not found")
			return
		}

		handler.logger.Error("change own password failed", "error", changeErr, "user_id", userID)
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

	adminUpdateInput := service.AdminUserUpdateInput{}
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

	updateErr := handler.userService.UpdateUserByAdmin(context.Request.Context(), targetUserID, adminUpdateInput)
	if updateErr != nil {
		if errors.Is(updateErr, service.ErrWeakPassword) {
			writeError(context, http.StatusBadRequest, "password must be at least 8 characters")
			return
		}

		if errors.Is(updateErr, service.ErrInvalidRole) {
			writeError(context, http.StatusBadRequest, "role must be user or admin")
			return
		}

		if errors.Is(updateErr, service.ErrEmptyUserUpdate) {
			writeError(context, http.StatusBadRequest, "at least one field is required: password or role")
			return
		}

		if errors.Is(updateErr, service.ErrUserNotFound) {
			writeError(context, http.StatusNotFound, "user not found")
			return
		}

		handler.logger.Error("admin update user failed", "error", updateErr, "target_user_id", targetUserID)
		writeError(context, http.StatusInternalServerError, "internal server error")
		return
	}

	context.JSON(http.StatusOK, gin.H{"status": "ok"})
}

// GetUserByID returns user profile by id for self or admin.
func (handler *Handler) GetUserByID(context *gin.Context) {
	requesterUserID, requesterRole, identityOK := extractIdentity(context)
	if !identityOK {
		writeError(context, http.StatusUnauthorized, "unauthorized")
		return
	}

	targetUserID := strings.TrimSpace(context.Param("id"))
	if targetUserID == "" {
		writeError(context, http.StatusBadRequest, "user id is required")
		return
	}

	user, getErr := handler.userService.GetByID(context.Request.Context(), requesterUserID, requesterRole, targetUserID)
	if getErr != nil {
		if errors.Is(getErr, service.ErrUserNotFound) {
			writeError(context, http.StatusNotFound, "user not found")
			return
		}

		if errors.Is(getErr, service.ErrUserAccessDenied) {
			writeError(context, http.StatusForbidden, "forbidden")
			return
		}

		handler.logger.Error("get user by id failed", "error", getErr, "requester_user_id", requesterUserID, "target_user_id", targetUserID)
		writeError(context, http.StatusInternalServerError, "internal server error")
		return
	}

	context.JSON(http.StatusOK, toUserResponse(*user))
}

// SearchUsers returns users filtered by role/email for admin.
func (handler *Handler) SearchUsers(context *gin.Context) {
	_, requesterRole, identityOK := extractIdentity(context)
	if !identityOK {
		writeError(context, http.StatusUnauthorized, "unauthorized")
		return
	}

	limit, offset, parseOK := parsePagination(context)
	if !parseOK {
		writeError(context, http.StatusBadRequest, "invalid pagination params")
		return
	}

	roleFilter := strings.TrimSpace(context.Query("role"))
	emailFilter := strings.TrimSpace(context.Query("email"))

	users, searchErr := handler.userService.Search(context.Request.Context(), requesterRole, roleFilter, emailFilter, limit, offset)
	if searchErr != nil {
		if errors.Is(searchErr, service.ErrUserAccessDenied) {
			writeError(context, http.StatusForbidden, "forbidden")
			return
		}

		if errors.Is(searchErr, service.ErrInvalidRole) {
			writeError(context, http.StatusBadRequest, "role must be user or admin")
			return
		}

		handler.logger.Error("search users failed", "error", searchErr)
		writeError(context, http.StatusInternalServerError, "internal server error")
		return
	}

	userResponses := make([]userResponse, 0, len(users))
	for _, user := range users {
		userResponses = append(userResponses, toUserResponse(user))
	}

	context.JSON(http.StatusOK, userResponses)
}

// CreateTelegramLinkToken creates one-time link token for telegram-bot account binding.
func (handler *Handler) CreateTelegramLinkToken(context *gin.Context) {
	userID, _, identityOK := extractIdentity(context)
	if !identityOK {
		writeError(context, http.StatusUnauthorized, "unauthorized")
		return
	}

	linkToken, expiresInSec, createErr := handler.userService.CreateTelegramLinkToken(context.Request.Context(), userID)
	if createErr != nil {
		if errors.Is(createErr, service.ErrUserNotFound) {
			writeError(context, http.StatusNotFound, "user not found")
			return
		}

		handler.logger.Error("create telegram link token failed", "error", createErr, "user_id", userID)
		writeError(context, http.StatusInternalServerError, "internal server error")
		return
	}

	normalizedBotUsername := strings.TrimPrefix(strings.TrimSpace(handler.telegramBotUsername), "@")
	if normalizedBotUsername == "" {
		writeError(context, http.StatusInternalServerError, "telegram bot username is not configured")
		return
	}

	context.JSON(http.StatusOK, telegramLinkTokenResponse{
		LinkToken:    linkToken,
		LinkURL:      fmt.Sprintf("https://t.me/%s?start=%s", normalizedBotUsername, linkToken),
		ExpiresInSec: expiresInSec,
	})
}

// UnlinkTelegramAccount removes Telegram binding for current user.
func (handler *Handler) UnlinkTelegramAccount(context *gin.Context) {
	userID, _, identityOK := extractIdentity(context)
	if !identityOK {
		writeError(context, http.StatusUnauthorized, "unauthorized")
		return
	}

	unlinkErr := handler.userService.UnlinkTelegram(context.Request.Context(), userID)
	if unlinkErr != nil {
		if errors.Is(unlinkErr, service.ErrUserNotFound) {
			writeError(context, http.StatusNotFound, "user not found")
			return
		}

		if errors.Is(unlinkErr, service.ErrTelegramNotLinked) {
			writeError(context, http.StatusBadRequest, "telegram is not linked")
			return
		}

		handler.logger.Error("unlink telegram account failed", "error", unlinkErr, "user_id", userID)
		writeError(context, http.StatusInternalServerError, "internal server error")
		return
	}

	context.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func toUserResponse(user models.User) userResponse {
	return userResponse{
		ID:             user.ID,
		Email:          user.Email,
		Role:           user.Role,
		TelegramLinked: user.TelegramChatID != nil,
		CreatedAt:      user.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
}
