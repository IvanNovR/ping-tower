package handlers

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"ping-tower/internal/service"
)

type createTargetRequest struct {
	Name           string            `json:"name"`
	URL            string            `json:"url"`
	ProbeType      string            `json:"probe_type"`
	Method         string            `json:"method"`
	RequestHeaders map[string]string `json:"request_headers"`
	IntervalSec    int               `json:"interval_sec"`
	TimeoutSec     int               `json:"timeout_sec"`
}

type updateTargetRequest struct {
	Name           *string            `json:"name"`
	URL            *string            `json:"url"`
	ProbeType      *string            `json:"probe_type"`
	Method         *string            `json:"method"`
	RequestHeaders *map[string]string `json:"request_headers"`
	IntervalSec    *int               `json:"interval_sec"`
	TimeoutSec     *int               `json:"timeout_sec"`
	IsActive       *bool              `json:"is_active"`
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

	createdTarget, createErr := handler.targetService.Create(context.Request.Context(), userID, service.CreateInput{
		Name:        request.Name,
		URL:         request.URL,
		ProbeType:   request.ProbeType,
		Method:      request.Method,
		Headers:     request.RequestHeaders,
		IntervalSec: request.IntervalSec,
		TimeoutSec:  request.TimeoutSec,
	})
	if createErr != nil {
		if errors.Is(createErr, service.ErrInvalidTargetInput) {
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
	userID, _, identityOK := extractIdentity(context)
	if !identityOK {
		writeError(context, http.StatusUnauthorized, "unauthorized")
		return
	}

	limit, offset, parseOK := parsePagination(context)
	if !parseOK {
		writeError(context, http.StatusBadRequest, "invalid pagination params")
		return
	}

	targetFilter, filterOK := parseTargetFilter(context)
	if !filterOK {
		writeError(context, http.StatusBadRequest, "invalid target filter params")
		return
	}

	targets, listErr := handler.targetService.List(context.Request.Context(), userID, limit, offset, targetFilter)
	if listErr != nil {
		handler.logger.Error("list targets failed", "error", listErr, "user_id", userID)
		writeError(context, http.StatusInternalServerError, "internal server error")
		return
	}

	context.JSON(http.StatusOK, targets)
}

// ListAllTargets returns all targets for admin.
func (handler *Handler) ListAllTargets(context *gin.Context) {
	_, role, identityOK := extractIdentity(context)
	if !identityOK {
		writeError(context, http.StatusUnauthorized, "unauthorized")
		return
	}

	limit, offset, parseOK := parsePagination(context)
	if !parseOK {
		writeError(context, http.StatusBadRequest, "invalid pagination params")
		return
	}

	targetFilter, filterOK := parseTargetFilter(context)
	if !filterOK {
		writeError(context, http.StatusBadRequest, "invalid target filter params")
		return
	}

	targets, listErr := handler.targetService.ListAllForAdmin(context.Request.Context(), role, limit, offset, targetFilter)
	if listErr != nil {
		if errors.Is(listErr, service.ErrTargetAccessDenied) {
			writeError(context, http.StatusForbidden, "forbidden")
			return
		}

		handler.logger.Error("list all targets failed", "error", listErr)
		writeError(context, http.StatusInternalServerError, "internal server error")
		return
	}

	context.JSON(http.StatusOK, targets)
}

// GetTargetByID returns a specific target by id.
func (handler *Handler) GetTargetByID(context *gin.Context) {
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

	target, getErr := handler.targetService.GetByID(context.Request.Context(), userID, role, targetID)
	if getErr != nil {
		if errors.Is(getErr, service.ErrTargetNotFound) {
			writeError(context, http.StatusNotFound, "target not found")
			return
		}

		if errors.Is(getErr, service.ErrTargetAccessDenied) {
			writeError(context, http.StatusForbidden, "forbidden")
			return
		}

		handler.logger.Error("get target by id failed", "error", getErr, "user_id", userID, "target_id", targetID)
		writeError(context, http.StatusInternalServerError, "internal server error")
		return
	}

	context.JSON(http.StatusOK, target)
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
		if errors.Is(statsErr, service.ErrTargetNotFound) {
			writeError(context, http.StatusNotFound, "target not found")
			return
		}

		if errors.Is(statsErr, service.ErrTargetAccessDenied) {
			writeError(context, http.StatusForbidden, "forbidden")
			return
		}

		handler.logger.Error("get target stats failed", "error", statsErr, "user_id", userID, "target_id", targetID)
		writeError(context, http.StatusInternalServerError, "internal server error")
		return
	}

	context.JSON(http.StatusOK, stats)
}

// GetTargetChecks returns recent check history for a target.
func (handler *Handler) GetTargetChecks(context *gin.Context) {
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

	limit, offset, parseOK := parsePagination(context)
	if !parseOK {
		writeError(context, http.StatusBadRequest, "invalid pagination params")
		return
	}

	checkResults, listErr := handler.targetService.ListChecks(context.Request.Context(), userID, role, targetID, limit, offset)
	if listErr != nil {
		if errors.Is(listErr, service.ErrTargetNotFound) {
			writeError(context, http.StatusNotFound, "target not found")
			return
		}

		if errors.Is(listErr, service.ErrTargetAccessDenied) {
			writeError(context, http.StatusForbidden, "forbidden")
			return
		}

		handler.logger.Error("get target checks failed", "error", listErr, "user_id", userID, "target_id", targetID)
		writeError(context, http.StatusInternalServerError, "internal server error")
		return
	}

	context.JSON(http.StatusOK, checkResults)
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

	updatedTarget, updateErr := handler.targetService.Update(context.Request.Context(), userID, role, targetID, service.UpdateInput{
		Name:        request.Name,
		URL:         request.URL,
		ProbeType:   request.ProbeType,
		Method:      request.Method,
		Headers:     request.RequestHeaders,
		IntervalSec: request.IntervalSec,
		TimeoutSec:  request.TimeoutSec,
		IsActive:    request.IsActive,
	})
	if updateErr != nil {
		if errors.Is(updateErr, service.ErrEmptyTargetUpdate) || errors.Is(updateErr, service.ErrInvalidTargetUpdate) {
			writeError(context, http.StatusBadRequest, "invalid target update payload")
			return
		}

		if errors.Is(updateErr, service.ErrTargetNotFound) {
			writeError(context, http.StatusNotFound, "target not found")
			return
		}

		if errors.Is(updateErr, service.ErrTargetAccessDenied) {
			writeError(context, http.StatusForbidden, "forbidden")
			return
		}

		handler.logger.Error("update target failed", "error", updateErr, "user_id", userID, "target_id", targetID)
		writeError(context, http.StatusInternalServerError, "internal server error")
		return
	}

	context.JSON(http.StatusOK, updatedTarget)
}

// DeleteTarget handles target deletion.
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
		if errors.Is(deleteErr, service.ErrTargetNotFound) {
			writeError(context, http.StatusNotFound, "target not found")
			return
		}

		if errors.Is(deleteErr, service.ErrTargetAccessDenied) {
			writeError(context, http.StatusForbidden, "forbidden")
			return
		}

		handler.logger.Error("delete target failed", "error", deleteErr, "user_id", userID, "target_id", targetID)
		writeError(context, http.StatusInternalServerError, "internal server error")
		return
	}

	context.Status(http.StatusNoContent)
}

func parseTargetFilter(context *gin.Context) (service.ListFilter, bool) {
	targetFilter := service.ListFilter{}

	nameQuery := strings.TrimSpace(context.Query("name"))
	if nameQuery != "" {
		targetFilter.NameContains = &nameQuery
	}

	urlQuery := strings.TrimSpace(context.Query("url"))
	if urlQuery != "" {
		targetFilter.URLContains = &urlQuery
	}

	probeTypeQuery := strings.TrimSpace(context.Query("probe_type"))
	if probeTypeQuery != "" {
		targetFilter.ProbeType = &probeTypeQuery
	}

	methodQuery := strings.TrimSpace(context.Query("method"))
	if methodQuery != "" {
		targetFilter.Method = &methodQuery
	}

	isActiveQuery := strings.TrimSpace(context.Query("is_active"))
	if isActiveQuery != "" {
		parsedIsActive, parseErr := strconv.ParseBool(isActiveQuery)
		if parseErr != nil {
			return service.ListFilter{}, false
		}
		targetFilter.IsActive = &parsedIsActive
	}

	return targetFilter, true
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
