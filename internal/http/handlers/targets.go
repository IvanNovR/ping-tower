package handlers

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	targetservice "ping-tower/internal/service/target"
)

type createTargetRequest struct {
	Name        string `json:"name"`
	URL         string `json:"url"`
	Method      string `json:"method"`
	IntervalSec int    `json:"interval_sec"`
	TimeoutSec  int    `json:"timeout_sec"`
}

type updateTargetRequest struct {
	Name        *string `json:"name"`
	URL         *string `json:"url"`
	Method      *string `json:"method"`
	IntervalSec *int    `json:"interval_sec"`
	TimeoutSec  *int    `json:"timeout_sec"`
	IsActive    *bool   `json:"is_active"`
}

// CreateTarget handles target creation.
func (handler *Handler) CreateTarget(context *gin.Context) {
	userID, role, identityOK := extractIdentity(context)
	if !identityOK {
		writeError(context, http.StatusUnauthorized, "unauthorized")
		return
	}

	var request createTargetRequest
	if bindErr := context.ShouldBindJSON(&request); bindErr != nil {
		writeError(context, http.StatusBadRequest, "invalid request body")
		return
	}

	createdTarget, createErr := handler.targetService.Create(context.Request.Context(), userID, targetservice.CreateInput{
		Name:        request.Name,
		URL:         request.URL,
		Method:      request.Method,
		IntervalSec: request.IntervalSec,
		TimeoutSec:  request.TimeoutSec,
	})
	if createErr != nil {
		if errors.Is(createErr, targetservice.ErrInvalidTargetInput) {
			writeError(context, http.StatusBadRequest, "invalid target payload")
			return
		}

		handler.logger.Error("create target failed", "error", createErr, "user_id", userID, "role", role)
		writeError(context, http.StatusInternalServerError, "internal server error")
		return
	}

	context.JSON(http.StatusCreated, createdTarget)
}

// ListTargets returns monitoring targets.
func (handler *Handler) ListTargets(context *gin.Context) {
	userID, role, identityOK := extractIdentity(context)
	if !identityOK {
		writeError(context, http.StatusUnauthorized, "unauthorized")
		return
	}

	limit, offset, parseOK := parsePagination(context)
	if !parseOK {
		writeError(context, http.StatusBadRequest, "invalid pagination params")
		return
	}

	targets, listErr := handler.targetService.List(context.Request.Context(), userID, role, limit, offset)
	if listErr != nil {
		handler.logger.Error("list targets failed", "error", listErr, "user_id", userID, "role", role)
		writeError(context, http.StatusInternalServerError, "internal server error")
		return
	}

	context.JSON(http.StatusOK, targets)
}

// GetTargetStats returns target statistics.
func (handler *Handler) GetTargetStats(context *gin.Context) {
	userID, role, identityOK := extractIdentity(context)
	if !identityOK {
		writeError(context, http.StatusUnauthorized, "unauthorized")
		return
	}

	targetID := strings.TrimSpace(context.Param("id"))
	if targetID == "" {
		writeError(context, http.StatusBadRequest, "target id is required")
		return
	}

	stats, statsErr := handler.targetService.GetStats(context.Request.Context(), userID, role, targetID)
	if statsErr != nil {
		if errors.Is(statsErr, targetservice.ErrTargetNotFound) {
			writeError(context, http.StatusNotFound, "target not found")
			return
		}

		if errors.Is(statsErr, targetservice.ErrTargetAccessDenied) {
			writeError(context, http.StatusForbidden, "forbidden")
			return
		}

		handler.logger.Error("get target stats failed", "error", statsErr, "user_id", userID, "target_id", targetID)
		writeError(context, http.StatusInternalServerError, "internal server error")
		return
	}

	context.JSON(http.StatusOK, stats)
}

// UpdateTarget handles target editing.
func (handler *Handler) UpdateTarget(context *gin.Context) {
	userID, role, identityOK := extractIdentity(context)
	if !identityOK {
		writeError(context, http.StatusUnauthorized, "unauthorized")
		return
	}

	targetID := strings.TrimSpace(context.Param("id"))
	if targetID == "" {
		writeError(context, http.StatusBadRequest, "target id is required")
		return
	}

	var request updateTargetRequest
	if bindErr := context.ShouldBindJSON(&request); bindErr != nil {
		writeError(context, http.StatusBadRequest, "invalid request body")
		return
	}

	updatedTarget, updateErr := handler.targetService.Update(context.Request.Context(), userID, role, targetID, targetservice.UpdateInput{
		Name:        request.Name,
		URL:         request.URL,
		Method:      request.Method,
		IntervalSec: request.IntervalSec,
		TimeoutSec:  request.TimeoutSec,
		IsActive:    request.IsActive,
	})
	if updateErr != nil {
		if errors.Is(updateErr, targetservice.ErrEmptyTargetUpdate) || errors.Is(updateErr, targetservice.ErrInvalidTargetUpdate) {
			writeError(context, http.StatusBadRequest, "invalid target update payload")
			return
		}

		if errors.Is(updateErr, targetservice.ErrTargetNotFound) {
			writeError(context, http.StatusNotFound, "target not found")
			return
		}

		if errors.Is(updateErr, targetservice.ErrTargetAccessDenied) {
			writeError(context, http.StatusForbidden, "forbidden")
			return
		}

		handler.logger.Error("update target failed", "error", updateErr, "user_id", userID, "target_id", targetID)
		writeError(context, http.StatusInternalServerError, "internal server error")
		return
	}

	context.JSON(http.StatusOK, updatedTarget)
}

// DeleteTarget handles target deactivation.
func (handler *Handler) DeleteTarget(context *gin.Context) {
	userID, role, identityOK := extractIdentity(context)
	if !identityOK {
		writeError(context, http.StatusUnauthorized, "unauthorized")
		return
	}

	targetID := strings.TrimSpace(context.Param("id"))
	if targetID == "" {
		writeError(context, http.StatusBadRequest, "target id is required")
		return
	}

	deleteErr := handler.targetService.Delete(context.Request.Context(), userID, role, targetID)
	if deleteErr != nil {
		if errors.Is(deleteErr, targetservice.ErrTargetNotFound) {
			writeError(context, http.StatusNotFound, "target not found")
			return
		}

		if errors.Is(deleteErr, targetservice.ErrTargetAccessDenied) {
			writeError(context, http.StatusForbidden, "forbidden")
			return
		}

		handler.logger.Error("delete target failed", "error", deleteErr, "user_id", userID, "target_id", targetID)
		writeError(context, http.StatusInternalServerError, "internal server error")
		return
	}

	context.Status(http.StatusNoContent)
}

func extractIdentity(context *gin.Context) (string, string, bool) {
	rawUserID, hasUserID := context.Get("user_id")
	rawRole, hasRole := context.Get("role")
	if !hasUserID || !hasRole {
		return "", "", false
	}

	userID, userIDOK := rawUserID.(string)
	role, roleOK := rawRole.(string)
	if !userIDOK || !roleOK {
		return "", "", false
	}

	trimmedUserID := strings.TrimSpace(userID)
	trimmedRole := strings.TrimSpace(role)
	if trimmedUserID == "" || trimmedRole == "" {
		return "", "", false
	}

	return trimmedUserID, trimmedRole, true
}

func parsePagination(context *gin.Context) (int, int, bool) {
	limit := 0
	offset := 0

	limitQuery := strings.TrimSpace(context.Query("limit"))
	if limitQuery != "" {
		parsedLimit, parseErr := strconv.Atoi(limitQuery)
		if parseErr != nil {
			return 0, 0, false
		}
		limit = parsedLimit
	}

	offsetQuery := strings.TrimSpace(context.Query("offset"))
	if offsetQuery != "" {
		parsedOffset, parseErr := strconv.Atoi(offsetQuery)
		if parseErr != nil {
			return 0, 0, false
		}
		offset = parsedOffset
	}

	return limit, offset, true
}
