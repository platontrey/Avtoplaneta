package security

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"auth-service/internal/domain"
)

const (
	TokenTypeAccess  = "access"
	TokenTypeRefresh = "refresh"

	AccessTokenTTL  = 3 * 24 * time.Hour
	RefreshTokenTTL = 30 * 24 * time.Hour
)

// JWTClaims структура claims для access JWT токена
type JWTClaims struct {
	UserID       int64  `json:"user_id"`
	Email        string `json:"email"`
	Role         string `json:"role"`
	Name         string `json:"name"`
	TokenType    string `json:"token_type"`
	TokenVersion int64  `json:"token_version"`
	jwt.RegisteredClaims
}

// RefreshClaims структура claims для refresh JWT токена
type RefreshClaims struct {
	UserID       int64  `json:"user_id"`
	TokenType    string `json:"token_type"`
	TokenVersion int64  `json:"token_version"`
	jwt.RegisteredClaims
}

// GenerateJWTTokens создает пару access и refresh токенов
func GenerateJWTTokens(user *domain.User, secret string) (accessToken, refreshToken string, err error) {
	if user == nil {
		return "", "", errors.New("user не может быть nil")
	}

	tokenVersion := user.EffectiveTokenVersion()
	now := time.Now()

	accessClaims := JWTClaims{
		UserID:       user.ID,
		Email:        user.Email,
		Role:         user.Role,
		Name:         user.Name,
		TokenType:    TokenTypeAccess,
		TokenVersion: tokenVersion,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(now.Add(AccessTokenTTL)),
			IssuedAt:  jwt.NewNumericDate(now),
			Subject:   fmt.Sprintf("%d", user.ID),
		},
	}

	accessTokenObj := jwt.NewWithClaims(jwt.SigningMethodHS256, accessClaims)
	accessToken, err = accessTokenObj.SignedString([]byte(secret))
	if err != nil {
		return "", "", fmt.Errorf("не удалось подписать access token: %w", err)
	}

	refreshClaims := RefreshClaims{
		UserID:       user.ID,
		TokenType:    TokenTypeRefresh,
		TokenVersion: tokenVersion,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(now.Add(RefreshTokenTTL)),
			IssuedAt:  jwt.NewNumericDate(now),
			Subject:   fmt.Sprintf("%d", user.ID),
		},
	}

	refreshTokenObj := jwt.NewWithClaims(jwt.SigningMethodHS256, refreshClaims)
	refreshToken, err = refreshTokenObj.SignedString([]byte(secret))
	if err != nil {
		return "", "", fmt.Errorf("не удалось подписать refresh token: %w", err)
	}

	return accessToken, refreshToken, nil
}

// ValidateJWTToken валидирует access токен (отклоняет refresh токены и токены без версии)
func ValidateJWTToken(tokenString, secret string) (*JWTClaims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &JWTClaims{}, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("неожиданный алгоритм подписи: %v", token.Header["alg"])
		}
		return []byte(secret), nil
	})

	if err != nil {
		return nil, fmt.Errorf("невалидный token: %w", err)
	}

	claims, ok := token.Claims.(*JWTClaims)
	if !ok || !token.Valid {
		return nil, errors.New("невалидные claims")
	}
	if claims.TokenType != TokenTypeAccess {
		return nil, errors.New("недопустимый тип токена: ожидается access token")
	}
	if claims.UserID <= 0 || claims.TokenVersion <= 0 {
		return nil, errors.New("невалидные claims в access token")
	}

	return claims, nil
}

// ValidateRefreshToken валидирует refresh токен и возвращает claims с UserID и TokenVersion
func ValidateRefreshToken(tokenString, secret string) (*RefreshClaims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &RefreshClaims{}, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("неожиданный алгоритм подписи: %v", token.Header["alg"])
		}
		return []byte(secret), nil
	})

	if err != nil {
		return nil, fmt.Errorf("невалидный refresh token: %w", err)
	}

	claims, ok := token.Claims.(*RefreshClaims)
	if !ok || !token.Valid {
		return nil, errors.New("невалидные claims в refresh token")
	}
	if claims.TokenType != TokenTypeRefresh {
		return nil, errors.New("недопустимый тип токена: ожидается refresh token")
	}

	var userID int64
	if _, err := fmt.Sscanf(claims.Subject, "%d", &userID); err != nil || userID <= 0 {
		return nil, errors.New("невалидный subject в refresh token")
	}
	if claims.UserID != 0 && claims.UserID != userID {
		return nil, errors.New("несоответствие user_id и subject в refresh token")
	}
	if claims.TokenVersion <= 0 {
		return nil, errors.New("невалидная версия refresh token")
	}
	claims.UserID = userID

	return claims, nil
}
