package auth

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"ping-tower/internal/config"
)

const (
	// AccessTokenType marks access JWTs.
	AccessTokenType = "access"
	// RefreshTokenType marks refresh JWTs.
	RefreshTokenType = "refresh"
)

// Claims defines JWT claims used by the API.
type Claims struct {
	UserID    string `json:"user_id"`
	Role      string `json:"role"`
	TokenType string `json:"token_type"`
	jwt.RegisteredClaims
}

// Manager issues and validates JWT tokens.
type Manager struct {
	secret         []byte
	accessTTL      time.Duration
	refreshTTL     time.Duration
	issuer         string
	audience       string
	accessTTLInSec int
}

// TokenPair contains generated access and refresh tokens.
type TokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
}

// NewManager creates a JWT manager using application config.
func NewManager(jwtConfig config.JWTConfig) (*Manager, error) {
	if jwtConfig.Secret == "" {
		return nil, fmt.Errorf("jwt secret is required")
	}

	if jwtConfig.AccessTTLSec <= 0 || jwtConfig.RefreshTTLSec <= 0 {
		return nil, fmt.Errorf("jwt ttl must be greater than zero")
	}

	return &Manager{
		secret:         []byte(jwtConfig.Secret),
		accessTTL:      time.Duration(jwtConfig.AccessTTLSec) * time.Second,
		refreshTTL:     time.Duration(jwtConfig.RefreshTTLSec) * time.Second,
		issuer:         jwtConfig.Issuer,
		audience:       jwtConfig.Audience,
		accessTTLInSec: jwtConfig.AccessTTLSec,
	}, nil
}

// GenerateTokenPair issues access and refresh JWT tokens for a user.
func (manager *Manager) GenerateTokenPair(userID string, role string) (*TokenPair, error) {
	accessToken, accessErr := manager.generateToken(userID, role, AccessTokenType, manager.accessTTL)
	if accessErr != nil {
		return nil, fmt.Errorf("generate access token: %w", accessErr)
	}

	refreshToken, refreshErr := manager.generateToken(userID, role, RefreshTokenType, manager.refreshTTL)
	if refreshErr != nil {
		return nil, fmt.Errorf("generate refresh token: %w", refreshErr)
	}

	return &TokenPair{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		TokenType:    "Bearer",
		ExpiresIn:    manager.accessTTLInSec,
	}, nil
}

// ParseAndValidate verifies token signature, standard claims and token type.
func (manager *Manager) ParseAndValidate(tokenString string, expectedTokenType string) (*Claims, error) {
	claims := &Claims{}
	token, parseErr := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return manager.secret, nil
	})
	if parseErr != nil {
		return nil, parseErr
	}

	if !token.Valid {
		return nil, fmt.Errorf("token is invalid")
	}

	if claims.TokenType != expectedTokenType {
		return nil, fmt.Errorf("unexpected token type")
	}

	if claims.Issuer != manager.issuer {
		return nil, fmt.Errorf("unexpected issuer")
	}

	if !containsAudience(claims.Audience, manager.audience) {
		return nil, fmt.Errorf("unexpected audience")
	}

	if claims.UserID == "" {
		return nil, fmt.Errorf("user_id is empty")
	}

	return claims, nil
}

// RefreshTTL returns refresh token ttl.
func (manager *Manager) RefreshTTL() time.Duration {
	return manager.refreshTTL
}

func (manager *Manager) generateToken(userID string, role string, tokenType string, tokenTTL time.Duration) (string, error) {
	now := time.Now().UTC()
	tokenID, tokenIDErr := generateTokenID()
	if tokenIDErr != nil {
		return "", tokenIDErr
	}

	claims := Claims{
		UserID:    userID,
		Role:      role,
		TokenType: tokenType,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    manager.issuer,
			Subject:   userID,
			Audience:  jwt.ClaimStrings{manager.audience},
			ExpiresAt: jwt.NewNumericDate(now.Add(tokenTTL)),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ID:        tokenID,
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, signedErr := token.SignedString(manager.secret)
	if signedErr != nil {
		return "", signedErr
	}

	return tokenString, nil
}

func generateTokenID() (string, error) {
	randomBytes := make([]byte, 16)
	if _, randomErr := rand.Read(randomBytes); randomErr != nil {
		return "", randomErr
	}

	return hex.EncodeToString(randomBytes), nil
}

func containsAudience(audiences jwt.ClaimStrings, expectedAudience string) bool {
	for _, audience := range audiences {
		if audience == expectedAudience {
			return true
		}
	}

	return false
}
