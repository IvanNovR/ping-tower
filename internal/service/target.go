package service

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"gorm.io/gorm"

	"ping-tower/internal/models"
	"ping-tower/internal/repository"
)

var (
	// ErrInvalidTargetInput means target payload is invalid.
	ErrInvalidTargetInput = errors.New("invalid target input")
	// ErrInvalidTargetUpdate means target update payload is invalid.
	ErrInvalidTargetUpdate = errors.New("invalid target update")
	// ErrEmptyTargetUpdate means no fields were provided for update.
	ErrEmptyTargetUpdate = errors.New("empty target update")
	// ErrTargetNotFound means requested target does not exist.
	ErrTargetNotFound = errors.New("target not found")
	// ErrTargetAccessDenied means user has no access to requested target.
	ErrTargetAccessDenied = errors.New("target access denied")
)

const (
	minimumIntervalSec     = 10
	minimumTimeoutSec      = 1
	defaultProbeType       = "http"
	defaultHTTPMethod      = "GET"
	maximumRequestHeaders  = 50
	maximumHeaderNameLen   = 256
	maximumHeaderValueLen  = 4096
	defaultTargetListLimit = 20
	maximumTargetListLimit = 100
	defaultCheckListLimit  = 100
	maximumCheckListLimit  = 500
)

var allowedHTTPMethods = map[string]struct{}{
	"GET":     {},
	"POST":    {},
	"PUT":     {},
	"PATCH":   {},
	"DELETE":  {},
	"HEAD":    {},
	"OPTIONS": {},
}

var allowedProbeTypes = map[string]struct{}{
	"http":                {},
	"tcp_connect":         {},
	"tls_handshake":       {},
	"dns_lookup":          {},
	"websocket_handshake": {},
}

// CreateInput contains fields required to create a target.
type CreateInput struct {
	Name        string
	URL         string
	ProbeType   string
	Method      string
	Headers     map[string]string
	IntervalSec int
	TimeoutSec  int
}

// UpdateInput contains editable target fields.
type UpdateInput struct {
	Name        *string
	URL         *string
	ProbeType   *string
	Method      *string
	Headers     *map[string]string
	IntervalSec *int
	TimeoutSec  *int
	IsActive    *bool
}

// ListFilter contains optional target search filters.
type ListFilter struct {
	NameContains *string
	URLContains  *string
	ProbeType    *string
	Method       *string
	IsActive     *bool
}

// Stats contains aggregated target statistics.
type Stats struct {
	Uptime24h     float64 `json:"uptime_24h"`
	AvgResponseMS int64   `json:"avg_response_ms"`
	Errors        int64   `json:"errors"`
}

// TargetService provides target use-cases.
type TargetService struct {
	targetRepository      *repository.TargetRepository
	checkResultRepository *repository.CheckResultRepository
}

// NewTargetService creates target service.
func NewTargetService(database *gorm.DB) *TargetService {
	return &TargetService{
		targetRepository:      repository.NewTargetRepository(database),
		checkResultRepository: repository.NewCheckResultRepository(database),
	}
}

// Create creates a monitoring target owned by the provided user.
func (service *TargetService) Create(context context.Context, ownerID string, input CreateInput) (*models.Target, error) {
	normalizedName := strings.TrimSpace(input.Name)
	normalizedURL := strings.TrimSpace(input.URL)
	normalizedProbeType := strings.TrimSpace(strings.ToLower(input.ProbeType))
	if normalizedProbeType == "" {
		normalizedProbeType = defaultProbeType
	}

	normalizedMethod, methodErr := normalizeMethodForProbe(normalizedProbeType, input.Method)
	if methodErr != nil {
		return nil, methodErr
	}

	if validationErr := validateCreateInput(normalizedName, normalizedURL, normalizedProbeType, normalizedMethod, input.IntervalSec, input.TimeoutSec); validationErr != nil {
		return nil, validationErr
	}

	normalizedHeaders, headersErr := normalizeRequestHeaders(input.Headers)
	if headersErr != nil {
		return nil, headersErr
	}

	targetID, targetIDErr := generateTargetID()
	if targetIDErr != nil {
		return nil, fmt.Errorf("generate target id: %w", targetIDErr)
	}

	now := time.Now().UTC()
	target := &models.Target{
		ID:             targetID,
		OwnerID:        ownerID,
		Name:           normalizedName,
		URL:            normalizedURL,
		ProbeType:      normalizedProbeType,
		Method:         normalizedMethod,
		RequestHeaders: normalizedHeaders,
		IntervalSec:    input.IntervalSec,
		TimeoutSec:     input.TimeoutSec,
		IsActive:       true,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	createErr := service.targetRepository.Create(context, target)
	if createErr != nil {
		return nil, fmt.Errorf("create target: %w", createErr)
	}

	return target, nil
}

// List returns only targets owned by the current user.
func (service *TargetService) List(context context.Context, userID string, limit int, offset int, filter ListFilter) ([]models.Target, error) {
	effectiveLimit, effectiveOffset := normalizeTargetPagination(limit, offset)
	normalizedFilter := normalizeTargetListFilter(filter)

	return service.targetRepository.ListByOwner(context, userID, normalizedFilter, effectiveLimit, effectiveOffset)
}

// ListAllForAdmin returns all existing targets for admin only.
func (service *TargetService) ListAllForAdmin(
	context context.Context,
	requesterRole string,
	limit int,
	offset int,
	filter ListFilter,
) ([]models.Target, error) {
	if requesterRole != models.UserRoleAdmin {
		return nil, ErrTargetAccessDenied
	}

	effectiveLimit, effectiveOffset := normalizeTargetPagination(limit, offset)
	normalizedFilter := normalizeTargetListFilter(filter)

	return service.targetRepository.ListAll(context, normalizedFilter, effectiveLimit, effectiveOffset)
}

// GetByID returns target by id for owner/admin.
func (service *TargetService) GetByID(context context.Context, userID string, role string, targetID string) (*models.Target, error) {
	target, findErr := service.targetRepository.FindByID(context, targetID)
	if findErr != nil {
		if errors.Is(findErr, gorm.ErrRecordNotFound) {
			return nil, ErrTargetNotFound
		}
		return nil, fmt.Errorf("find target by id: %w", findErr)
	}

	if role != models.UserRoleAdmin && target.OwnerID != userID {
		return nil, ErrTargetAccessDenied
	}

	return target, nil
}

// GetStats returns target stats for the last 24 hours with access validation.
func (service *TargetService) GetStats(context context.Context, userID string, role string, targetID string) (*Stats, error) {
	target, findErr := service.targetRepository.FindByID(context, targetID)
	if findErr != nil {
		if errors.Is(findErr, gorm.ErrRecordNotFound) {
			return nil, ErrTargetNotFound
		}
		return nil, fmt.Errorf("find target for stats: %w", findErr)
	}

	if role != models.UserRoleAdmin && target.OwnerID != userID {
		return nil, ErrTargetAccessDenied
	}

	statsRow, statsErr := service.targetRepository.GetStats24h(context, targetID, time.Now().UTC().Add(-24*time.Hour))
	if statsErr != nil {
		return nil, fmt.Errorf("get target stats: %w", statsErr)
	}

	return &Stats{
		Uptime24h:     statsRow.Uptime24h,
		AvgResponseMS: statsRow.AvgResponseMS,
		Errors:        statsRow.Errors,
	}, nil
}

// ListChecks returns raw check history for target with access validation.
func (service *TargetService) ListChecks(
	context context.Context,
	userID string,
	role string,
	targetID string,
	limit int,
	offset int,
) ([]models.CheckResult, error) {
	target, findErr := service.targetRepository.FindByID(context, targetID)
	if findErr != nil {
		if errors.Is(findErr, gorm.ErrRecordNotFound) {
			return nil, ErrTargetNotFound
		}
		return nil, fmt.Errorf("find target for checks: %w", findErr)
	}

	if role != models.UserRoleAdmin && target.OwnerID != userID {
		return nil, ErrTargetAccessDenied
	}

	effectiveLimit := limit
	if effectiveLimit <= 0 {
		effectiveLimit = defaultCheckListLimit
	}
	if effectiveLimit > maximumCheckListLimit {
		effectiveLimit = maximumCheckListLimit
	}

	effectiveOffset := offset
	if effectiveOffset < 0 {
		effectiveOffset = 0
	}

	checkResults, listErr := service.checkResultRepository.ListByTarget(context, targetID, effectiveLimit, effectiveOffset)
	if listErr != nil {
		return nil, fmt.Errorf("list checks by target: %w", listErr)
	}

	return checkResults, nil
}

// Update edits target fields for owner/admin.
func (service *TargetService) Update(context context.Context, userID string, role string, targetID string, input UpdateInput) (*models.Target, error) {
	target, findErr := service.targetRepository.FindByID(context, targetID)
	if findErr != nil {
		if errors.Is(findErr, gorm.ErrRecordNotFound) {
			return nil, ErrTargetNotFound
		}
		return nil, fmt.Errorf("find target for update: %w", findErr)
	}

	if role != models.UserRoleAdmin && target.OwnerID != userID {
		return nil, ErrTargetAccessDenied
	}

	updates := map[string]interface{}{}
	effectiveURL := target.URL
	effectiveProbeType := strings.TrimSpace(strings.ToLower(target.ProbeType))
	if effectiveProbeType == "" {
		effectiveProbeType = defaultProbeType
	}
	effectiveMethod := target.Method
	if strings.TrimSpace(effectiveMethod) == "" {
		effectiveMethod = defaultHTTPMethod
	}

	if input.Name != nil {
		trimmedName := strings.TrimSpace(*input.Name)
		if trimmedName == "" {
			return nil, ErrInvalidTargetUpdate
		}
		updates["name"] = trimmedName
	}

	if input.URL != nil {
		trimmedURL := strings.TrimSpace(*input.URL)
		if trimmedURL == "" {
			return nil, ErrInvalidTargetUpdate
		}
		effectiveURL = trimmedURL
		updates["url"] = trimmedURL
	}

	if input.ProbeType != nil {
		normalizedProbeType := strings.TrimSpace(strings.ToLower(*input.ProbeType))
		if _, exists := allowedProbeTypes[normalizedProbeType]; !exists {
			return nil, ErrInvalidTargetUpdate
		}
		effectiveProbeType = normalizedProbeType
		updates["probe_type"] = normalizedProbeType
	}

	if input.Method != nil {
		effectiveMethod = strings.ToUpper(strings.TrimSpace(*input.Method))
	}

	normalizedEffectiveMethod, methodErr := normalizeMethodForProbe(effectiveProbeType, effectiveMethod)
	if methodErr != nil {
		return nil, ErrInvalidTargetUpdate
	}

	if input.Method != nil || input.ProbeType != nil {
		updates["method"] = normalizedEffectiveMethod
	}

	if !isValidTargetEndpoint(effectiveProbeType, effectiveURL) {
		return nil, ErrInvalidTargetUpdate
	}

	if input.Headers != nil {
		normalizedHeaders, headersErr := normalizeRequestHeaders(*input.Headers)
		if headersErr != nil {
			return nil, ErrInvalidTargetUpdate
		}
		updates["request_headers"] = normalizedHeaders
	}

	if input.IntervalSec != nil {
		if *input.IntervalSec < minimumIntervalSec {
			return nil, ErrInvalidTargetUpdate
		}
		updates["interval_sec"] = *input.IntervalSec
	}

	if input.TimeoutSec != nil {
		if *input.TimeoutSec < minimumTimeoutSec {
			return nil, ErrInvalidTargetUpdate
		}
		updates["timeout_sec"] = *input.TimeoutSec
	}

	if input.IsActive != nil {
		updates["is_active"] = *input.IsActive
	}

	if len(updates) == 0 {
		return nil, ErrEmptyTargetUpdate
	}

	updates["updated_at"] = time.Now().UTC()

	updateErr := service.targetRepository.UpdateFields(context, targetID, updates)
	if updateErr != nil {
		if errors.Is(updateErr, gorm.ErrRecordNotFound) {
			return nil, ErrTargetNotFound
		}
		return nil, fmt.Errorf("update target fields: %w", updateErr)
	}

	updatedTarget, reloadErr := service.targetRepository.FindByID(context, targetID)
	if reloadErr != nil {
		return nil, fmt.Errorf("reload updated target: %w", reloadErr)
	}

	return updatedTarget, nil
}

// Delete permanently removes target for owner/admin.
func (service *TargetService) Delete(context context.Context, userID string, role string, targetID string) error {
	target, findErr := service.targetRepository.FindByID(context, targetID)
	if findErr != nil {
		if errors.Is(findErr, gorm.ErrRecordNotFound) {
			return ErrTargetNotFound
		}
		return fmt.Errorf("find target for delete: %w", findErr)
	}

	if role != models.UserRoleAdmin && target.OwnerID != userID {
		return ErrTargetAccessDenied
	}

	deleteErr := service.targetRepository.DeleteByID(context, targetID)
	if deleteErr != nil {
		if errors.Is(deleteErr, gorm.ErrRecordNotFound) {
			return ErrTargetNotFound
		}
		return fmt.Errorf("delete target: %w", deleteErr)
	}

	return nil
}

func validateCreateInput(name string, rawURL string, probeType string, method string, intervalSec int, timeoutSec int) error {
	if name == "" || rawURL == "" {
		return ErrInvalidTargetInput
	}

	if _, exists := allowedProbeTypes[probeType]; !exists {
		return ErrInvalidTargetInput
	}

	if !isValidTargetEndpoint(probeType, rawURL) {
		return ErrInvalidTargetInput
	}

	if _, exists := allowedHTTPMethods[method]; !exists {
		return ErrInvalidTargetInput
	}

	if intervalSec < minimumIntervalSec || timeoutSec < minimumTimeoutSec {
		return ErrInvalidTargetInput
	}

	return nil
}

func normalizeMethodForProbe(probeType string, rawMethod string) (string, error) {
	normalizedMethod := strings.ToUpper(strings.TrimSpace(rawMethod))
	if normalizedMethod == "" {
		normalizedMethod = defaultHTTPMethod
	}

	if probeType == "http" {
		if _, exists := allowedHTTPMethods[normalizedMethod]; !exists {
			return "", ErrInvalidTargetInput
		}
		return normalizedMethod, nil
	}

	if probeType == "websocket_handshake" {
		if normalizedMethod != defaultHTTPMethod {
			return "", ErrInvalidTargetInput
		}
		return normalizedMethod, nil
	}

	return defaultHTTPMethod, nil
}

func isValidTargetEndpoint(probeType string, rawEndpoint string) bool {
	trimmedEndpoint := strings.TrimSpace(rawEndpoint)
	if trimmedEndpoint == "" {
		return false
	}

	switch probeType {
	case "http":
		parsedURL, parseErr := url.ParseRequestURI(trimmedEndpoint)
		if parseErr != nil {
			return false
		}
		return parsedURL.Scheme == "http" || parsedURL.Scheme == "https"
	case "websocket_handshake":
		parsedURL, parseErr := url.ParseRequestURI(trimmedEndpoint)
		if parseErr != nil {
			return false
		}
		return parsedURL.Scheme == "ws" || parsedURL.Scheme == "wss"
	case "tcp_connect", "tls_handshake":
		host, port, splitErr := net.SplitHostPort(trimmedEndpoint)
		if splitErr != nil {
			return false
		}
		return strings.TrimSpace(host) != "" && strings.TrimSpace(port) != ""
	case "dns_lookup":
		if strings.Contains(trimmedEndpoint, "/") || strings.Contains(trimmedEndpoint, ":") {
			return false
		}
		return len(trimmedEndpoint) <= 253
	default:
		return false
	}
}

func normalizeRequestHeaders(rawHeaders map[string]string) (map[string]string, error) {
	if len(rawHeaders) == 0 {
		return map[string]string{}, nil
	}

	if len(rawHeaders) > maximumRequestHeaders {
		return nil, ErrInvalidTargetInput
	}

	normalizedHeaders := make(map[string]string, len(rawHeaders))
	for rawHeaderName, rawHeaderValue := range rawHeaders {
		normalizedHeaderName := strings.TrimSpace(rawHeaderName)
		if normalizedHeaderName == "" || len(normalizedHeaderName) > maximumHeaderNameLen {
			return nil, ErrInvalidTargetInput
		}

		normalizedHeaderValue := strings.TrimSpace(rawHeaderValue)
		if len(normalizedHeaderValue) > maximumHeaderValueLen {
			return nil, ErrInvalidTargetInput
		}

		normalizedHeaders[normalizedHeaderName] = normalizedHeaderValue
	}

	return normalizedHeaders, nil
}

func isValidTargetURL(rawURL string) bool {
	parsedURL, parseErr := url.ParseRequestURI(rawURL)
	if parseErr != nil {
		return false
	}

	return parsedURL.Scheme == "http" || parsedURL.Scheme == "https"
}

func normalizeTargetPagination(limit int, offset int) (int, int) {
	effectiveLimit := limit
	if effectiveLimit <= 0 {
		effectiveLimit = defaultTargetListLimit
	}
	if effectiveLimit > maximumTargetListLimit {
		effectiveLimit = maximumTargetListLimit
	}

	effectiveOffset := offset
	if effectiveOffset < 0 {
		effectiveOffset = 0
	}

	return effectiveLimit, effectiveOffset
}

func normalizeTargetListFilter(filter ListFilter) repository.TargetFilter {
	normalizedFilter := repository.TargetFilter{IsActive: filter.IsActive}

	if filter.NameContains != nil {
		trimmedName := strings.TrimSpace(*filter.NameContains)
		normalizedFilter.NameContains = &trimmedName
	}

	if filter.URLContains != nil {
		trimmedURL := strings.TrimSpace(*filter.URLContains)
		normalizedFilter.URLContains = &trimmedURL
	}

	if filter.Method != nil {
		normalizedMethod := strings.ToUpper(strings.TrimSpace(*filter.Method))
		if normalizedMethod != "" {
			normalizedFilter.Method = &normalizedMethod
		}
	}

	if filter.ProbeType != nil {
		normalizedProbeType := strings.ToLower(strings.TrimSpace(*filter.ProbeType))
		if normalizedProbeType != "" {
			normalizedFilter.ProbeType = &normalizedProbeType
		}
	}

	return normalizedFilter
}

func generateTargetID() (string, error) {
	uuidBytes := make([]byte, 16)
	if _, randomErr := rand.Read(uuidBytes); randomErr != nil {
		return "", randomErr
	}

	uuidBytes[6] = (uuidBytes[6] & 0x0f) | 0x40
	uuidBytes[8] = (uuidBytes[8] & 0x3f) | 0x80

	return fmt.Sprintf(
		"%08x-%04x-%04x-%04x-%012x",
		uuidBytes[0:4],
		uuidBytes[4:6],
		uuidBytes[6:8],
		uuidBytes[8:10],
		uuidBytes[10:16],
	), nil
}
