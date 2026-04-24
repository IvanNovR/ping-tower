package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	jwtmanager "ping-tower/internal/auth"
	"ping-tower/internal/models"
	"ping-tower/internal/repository"
	"ping-tower/internal/telegram"
)

var (
	// ErrUserAlreadyExists means user with this email already exists.
	ErrUserAlreadyExists = errors.New("user already exists")
	// ErrWeakPassword means provided password does not meet minimal requirements.
	ErrWeakPassword = errors.New("weak password")
	// ErrInvalidCredentials means provided login credentials are invalid.
	ErrInvalidCredentials = errors.New("invalid credentials")
	// ErrInvalidRefreshToken means provided refresh token is invalid or revoked.
	ErrInvalidRefreshToken = errors.New("invalid refresh token")
	// ErrUserNotFound means target user does not exist.
	ErrUserNotFound = errors.New("user not found")
	// ErrInvalidRole means provided role is not allowed.
	ErrInvalidRole = errors.New("invalid role")
	// ErrEmptyUserUpdate means no fields were provided for user update.
	ErrEmptyUserUpdate = errors.New("empty user update")
	// ErrUserAccessDenied means current user has no access to requested operation.
	ErrUserAccessDenied = errors.New("user access denied")
	// ErrTelegramNotLinked means user has no Telegram binding to remove.
	ErrTelegramNotLinked = errors.New("telegram not linked")
	// ErrInvalidCurrentPassword means current password provided by user is invalid.
	ErrInvalidCurrentPassword = errors.New("invalid current password")
)

const refreshTokenPrefix = "auth:refresh:"

const (
	minPasswordLength    = 8
	defaultUserListLimit = 20
	maximumUserListLimit = 100
)

// UserService provides auth use-cases.
type UserService struct {
	logger         *slog.Logger
	userRepository *repository.UserRepository
	redisClient    *redis.Client
	tokenManager   *jwtmanager.Manager
	linkTokenTTL   time.Duration
}

// AdminUserUpdateInput describes fields that admin can change for a user.
type AdminUserUpdateInput struct {
	Password *string
	Role     *string
}

// NewUserService creates auth service.
func NewUserService(
	logger *slog.Logger,
	database *gorm.DB,
	redisClient *redis.Client,
	tokenManager *jwtmanager.Manager,
	linkTokenTTL time.Duration,
) *UserService {
	effectiveLinkTokenTTL := linkTokenTTL
	if effectiveLinkTokenTTL <= 0 {
		effectiveLinkTokenTTL = 10 * time.Minute
	}

	return &UserService{
		logger:         logger,
		userRepository: repository.NewUserRepository(database),
		redisClient:    redisClient,
		tokenManager:   tokenManager,
		linkTokenTTL:   effectiveLinkTokenTTL,
	}
}

// CreateTelegramLinkToken creates a one-time token used by telegram-bot to bind chat with user.
func (service *UserService) CreateTelegramLinkToken(context context.Context, userID string) (string, int, error) {
	_, findErr := service.userRepository.FindByID(context, userID)
	if findErr != nil {
		if errors.Is(findErr, gorm.ErrRecordNotFound) {
			return "", 0, ErrUserNotFound
		}
		return "", 0, fmt.Errorf("find user for telegram link: %w", findErr)
	}

	randomBytes := make([]byte, 24)
	if _, randomErr := rand.Read(randomBytes); randomErr != nil {
		return "", 0, fmt.Errorf("generate telegram link token: %w", randomErr)
	}

	linkToken := hex.EncodeToString(randomBytes)
	redisKey := telegram.BuildLinkTokenKey(linkToken)
	if setErr := service.redisClient.Set(context, redisKey, userID, service.linkTokenTTL).Err(); setErr != nil {
		return "", 0, fmt.Errorf("store telegram link token: %w", setErr)
	}

	return linkToken, int(service.linkTokenTTL.Seconds()), nil
}

// UnlinkTelegram removes Telegram account binding for user.
func (service *UserService) UnlinkTelegram(context context.Context, userID string) error {
	user, findErr := service.userRepository.FindByID(context, userID)
	if findErr != nil {
		if errors.Is(findErr, gorm.ErrRecordNotFound) {
			return ErrUserNotFound
		}
		return fmt.Errorf("find user for telegram unlink: %w", findErr)
	}

	if user.TelegramChatID == nil {
		return ErrTelegramNotLinked
	}

	unlinkErr := service.userRepository.UnlinkTelegramBinding(context, userID)
	if unlinkErr != nil {
		if errors.Is(unlinkErr, gorm.ErrRecordNotFound) {
			return ErrUserNotFound
		}
		return fmt.Errorf("unlink telegram binding: %w", unlinkErr)
	}

	return nil
}

// ChangeOwnPassword changes password for current authenticated user.
func (service *UserService) ChangeOwnPassword(
	context context.Context,
	userID string,
	currentPassword string,
	newPassword string,
) error {
	if len(newPassword) < minPasswordLength {
		return ErrWeakPassword
	}

	user, findErr := service.userRepository.FindByID(context, userID)
	if findErr != nil {
		if errors.Is(findErr, gorm.ErrRecordNotFound) {
			return ErrUserNotFound
		}
		return fmt.Errorf("find user for password change: %w", findErr)
	}

	compareErr := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(currentPassword))
	if compareErr != nil {
		return ErrInvalidCurrentPassword
	}

	hashedPasswordBytes, hashErr := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if hashErr != nil {
		return fmt.Errorf("hash new password: %w", hashErr)
	}

	hashedPassword := string(hashedPasswordBytes)
	updateErr := service.userRepository.UpdateAuthFields(context, userID, &hashedPassword, nil)
	if updateErr != nil {
		if errors.Is(updateErr, gorm.ErrRecordNotFound) {
			return ErrUserNotFound
		}
		return fmt.Errorf("update password for current user: %w", updateErr)
	}

	return nil
}

// Register creates a new user and issues token pair.
func (service *UserService) Register(context context.Context, email string, password string) (*jwtmanager.TokenPair, error) {
	normalizedEmail := strings.ToLower(strings.TrimSpace(email))
	if len(password) < minPasswordLength {
		return nil, ErrWeakPassword
	}

	passwordHash, hashErr := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if hashErr != nil {
		return nil, fmt.Errorf("hash password: %w", hashErr)
	}

	userID, userIDErr := generateUserID()
	if userIDErr != nil {
		return nil, fmt.Errorf("generate user id: %w", userIDErr)
	}

	newUser := &models.User{
		ID:           userID,
		Email:        normalizedEmail,
		PasswordHash: string(passwordHash),
		Role:         models.UserRoleUser,
	}

	createErr := service.userRepository.Create(context, newUser)
	if createErr != nil {
		var postgresError *pgconn.PgError
		if errors.As(createErr, &postgresError) && postgresError.Code == "23505" {
			return nil, ErrUserAlreadyExists
		}

		return nil, fmt.Errorf("create user: %w", createErr)
	}

	tokenPair, tokenErr := service.tokenManager.GenerateTokenPair(newUser.ID, newUser.Role)
	if tokenErr != nil {
		return nil, fmt.Errorf("generate token pair for new user: %w", tokenErr)
	}

	storeErr := service.storeRefreshToken(context, tokenPair.RefreshToken, newUser.ID)
	if storeErr != nil {
		return nil, fmt.Errorf("store refresh token for new user: %w", storeErr)
	}

	return tokenPair, nil
}

// Login validates credentials and issues token pair.
func (service *UserService) Login(context context.Context, email string, password string) (*jwtmanager.TokenPair, error) {
	user, userErr := service.userRepository.FindByEmail(context, strings.ToLower(strings.TrimSpace(email)))
	if userErr != nil {
		if errors.Is(userErr, gorm.ErrRecordNotFound) {
			return nil, ErrInvalidCredentials
		}
		return nil, fmt.Errorf("find user for login: %w", userErr)
	}

	compareErr := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password))
	if compareErr != nil {
		return nil, ErrInvalidCredentials
	}

	tokenPair, tokenErr := service.tokenManager.GenerateTokenPair(user.ID, user.Role)
	if tokenErr != nil {
		return nil, fmt.Errorf("generate token pair: %w", tokenErr)
	}

	storeErr := service.storeRefreshToken(context, tokenPair.RefreshToken, user.ID)
	if storeErr != nil {
		return nil, fmt.Errorf("store refresh token: %w", storeErr)
	}

	return tokenPair, nil
}

// Refresh rotates refresh token and issues a new token pair.
func (service *UserService) Refresh(context context.Context, refreshToken string) (*jwtmanager.TokenPair, error) {
	claims, claimsErr := service.tokenManager.ParseAndValidate(refreshToken, jwtmanager.RefreshTokenType)
	if claimsErr != nil {
		return nil, ErrInvalidRefreshToken
	}

	isActive, activeErr := service.isRefreshTokenActive(context, refreshToken, claims.UserID)
	if activeErr != nil {
		return nil, fmt.Errorf("check refresh token activity: %w", activeErr)
	}
	if !isActive {
		return nil, ErrInvalidRefreshToken
	}

	newTokenPair, tokenErr := service.tokenManager.GenerateTokenPair(claims.UserID, claims.Role)
	if tokenErr != nil {
		return nil, fmt.Errorf("generate rotated token pair: %w", tokenErr)
	}

	rotateErr := service.rotateRefreshToken(context, refreshToken, newTokenPair.RefreshToken, claims.UserID)
	if rotateErr != nil {
		return nil, fmt.Errorf("rotate refresh token: %w", rotateErr)
	}

	return newTokenPair, nil
}

// Logout revokes a refresh token.
func (service *UserService) Logout(context context.Context, userID string, refreshToken string) error {
	claims, claimsErr := service.tokenManager.ParseAndValidate(refreshToken, jwtmanager.RefreshTokenType)
	if claimsErr != nil {
		return ErrInvalidRefreshToken
	}

	if claims.UserID != userID {
		return ErrInvalidRefreshToken
	}

	revokeErr := service.revokeRefreshToken(context, refreshToken)
	if revokeErr != nil {
		return fmt.Errorf("revoke refresh token: %w", revokeErr)
	}

	return nil
}

// UpdateUserByAdmin updates user password and/or role.
func (service *UserService) UpdateUserByAdmin(context context.Context, targetUserID string, input AdminUserUpdateInput) error {
	if input.Password == nil && input.Role == nil {
		return ErrEmptyUserUpdate
	}

	var passwordHash *string
	if input.Password != nil {
		if len(*input.Password) < minPasswordLength {
			return ErrWeakPassword
		}

		hashedPasswordBytes, hashErr := bcrypt.GenerateFromPassword([]byte(*input.Password), bcrypt.DefaultCost)
		if hashErr != nil {
			return fmt.Errorf("hash new password: %w", hashErr)
		}

		hashedPassword := string(hashedPasswordBytes)
		passwordHash = &hashedPassword
	}

	var normalizedRole *string
	if input.Role != nil {
		trimmedRole := strings.TrimSpace(*input.Role)
		if trimmedRole != models.UserRoleUser && trimmedRole != models.UserRoleAdmin {
			return ErrInvalidRole
		}

		normalizedRole = &trimmedRole
	}

	updateErr := service.userRepository.UpdateAuthFields(context, targetUserID, passwordHash, normalizedRole)
	if updateErr != nil {
		if errors.Is(updateErr, gorm.ErrRecordNotFound) {
			return ErrUserNotFound
		}
		return fmt.Errorf("update user auth fields: %w", updateErr)
	}

	return nil
}

// GetByID returns user profile available for requester.
func (service *UserService) GetByID(
	context context.Context,
	requesterUserID string,
	requesterRole string,
	targetUserID string,
) (*models.User, error) {
	if requesterRole != models.UserRoleAdmin && requesterUserID != targetUserID {
		return nil, ErrUserAccessDenied
	}

	user, findErr := service.userRepository.FindByID(context, targetUserID)
	if findErr != nil {
		if errors.Is(findErr, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, fmt.Errorf("find user by id: %w", findErr)
	}

	return user, nil
}

// Search returns users filtered by role/email for admin requester.
func (service *UserService) Search(
	context context.Context,
	requesterRole string,
	roleFilter string,
	emailFilter string,
	limit int,
	offset int,
) ([]models.User, error) {
	if requesterRole != models.UserRoleAdmin {
		return nil, ErrUserAccessDenied
	}

	normalizedRoleFilter := strings.TrimSpace(roleFilter)
	if normalizedRoleFilter != "" && normalizedRoleFilter != models.UserRoleUser && normalizedRoleFilter != models.UserRoleAdmin {
		return nil, ErrInvalidRole
	}

	effectiveLimit, effectiveOffset := normalizeUserPagination(limit, offset)
	users, listErr := service.userRepository.ListWithFilters(
		context,
		normalizedRoleFilter,
		emailFilter,
		effectiveLimit,
		effectiveOffset,
	)
	if listErr != nil {
		return nil, fmt.Errorf("search users: %w", listErr)
	}

	return users, nil
}

func (service *UserService) storeRefreshToken(context context.Context, refreshToken string, userID string) error {
	refreshKey := buildRefreshTokenKey(refreshToken)
	setErr := service.redisClient.Set(context, refreshKey, userID, service.tokenManager.RefreshTTL()).Err()
	if setErr != nil {
		return setErr
	}

	return nil
}

func (service *UserService) rotateRefreshToken(context context.Context, oldToken string, newToken string, userID string) error {
	oldRefreshKey := buildRefreshTokenKey(oldToken)
	newRefreshKey := buildRefreshTokenKey(newToken)

	pipeline := service.redisClient.TxPipeline()
	pipeline.Del(context, oldRefreshKey)
	pipeline.Set(context, newRefreshKey, userID, service.tokenManager.RefreshTTL())

	if _, execErr := pipeline.Exec(context); execErr != nil {
		return execErr
	}

	return nil
}

func (service *UserService) revokeRefreshToken(context context.Context, refreshToken string) error {
	refreshKey := buildRefreshTokenKey(refreshToken)
	deleteErr := service.redisClient.Del(context, refreshKey).Err()
	if deleteErr != nil {
		return deleteErr
	}

	return nil
}

func (service *UserService) isRefreshTokenActive(context context.Context, refreshToken string, expectedUserID string) (bool, error) {
	refreshKey := buildRefreshTokenKey(refreshToken)
	storedUserID, getErr := service.redisClient.Get(context, refreshKey).Result()
	if getErr != nil {
		if errors.Is(getErr, redis.Nil) {
			return false, nil
		}
		return false, getErr
	}

	return storedUserID == expectedUserID, nil
}

func buildRefreshTokenKey(refreshToken string) string {
	tokenChecksum := sha256.Sum256([]byte(refreshToken))
	return refreshTokenPrefix + hex.EncodeToString(tokenChecksum[:])
}

func generateUserID() (string, error) {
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

func normalizeUserPagination(limit int, offset int) (int, int) {
	effectiveLimit := limit
	if effectiveLimit <= 0 {
		effectiveLimit = defaultUserListLimit
	}
	if effectiveLimit > maximumUserListLimit {
		effectiveLimit = maximumUserListLimit
	}

	effectiveOffset := offset
	if effectiveOffset < 0 {
		effectiveOffset = 0
	}

	return effectiveLimit, effectiveOffset
}
