package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/markbates/goth/gothic"

	"auth-service/internal/domain"
	"auth-service/internal/security"
	"avtoplaneta/pkg/logger"
)

var googleTokenInfoURL = "https://oauth2.googleapis.com/tokeninfo"

// GoogleAuthHandler инициирует поток веб-авторизации через Google OAuth
func (h *Handler) GoogleAuthHandler(c *gin.Context) {
	if os.Getenv("GOOGLE_CLIENT_ID") == "" {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Google аутентификация не настроена"})
		return
	}

	gothic.BeginAuthHandler(c.Writer, c.Request)
}

// GoogleAuthCallbackHandler обрабатывает возврат после Google OAuth
func (h *Handler) GoogleAuthCallbackHandler(c *gin.Context) {
	user, err := gothic.CompleteUserAuth(c.Writer, c.Request)
	if err != nil {
		slog.WarnContext(c.Request.Context(), "Google OAuth callback failed", logger.Err(err), slog.String("ip", c.ClientIP()))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Не удалось завершить аутентификацию"})
		return
	}

	createdUser, err := h.authService.CreateUserFromGoogle(c.Request.Context(), user.Email, user.Name)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "Failed to create user from Google", logger.Err(err), slog.String("email", user.Email))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Не удалось создать пользователя"})
		return
	}

	var csrfToken string
	if h.authService != nil {
		if tok, err := h.authService.GenerateCSRFToken(c.Request.Context(), &createdUser.ID); err == nil {
			csrfToken = tok
		}
	}

	if h.sessionStore != nil {
		session, _ := h.sessionStore.Get(c.Request, "auth-session")
		if session != nil {
			session.Values["user_id"] = createdUser.ID
			session.Values["login_time"] = time.Now().Unix()
			if csrfToken != "" {
				session.Values["csrf_token"] = csrfToken
			}
			if err := h.sessionStore.Save(c.Request, c.Writer, session); err != nil {
				slog.ErrorContext(c.Request.Context(), "Failed to save session", logger.Err(err))
				c.JSON(http.StatusInternalServerError, gin.H{"error": "Не удалось создать сессию"})
				return
			}
		}
	}

	if csrfToken != "" {
		c.Header("X-CSRF-Token", csrfToken)
	}

	slog.InfoContext(c.Request.Context(), "Google login successful",
		slog.String("email", createdUser.Email),
		slog.String("ip", c.ClientIP()),
	)

	c.JSON(http.StatusOK, createdUser)
}

// GoogleMobileAuthHandler обрабатывает авторизацию мобильного приложения по Google ID token
func (h *Handler) GoogleMobileAuthHandler(c *gin.Context) {
	var req struct {
		IDToken string `json:"id_token" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id_token обязателен"})
		return
	}

	client := &http.Client{Timeout: 10 * time.Second}
	reqURL := fmt.Sprintf("%s?id_token=%s", googleTokenInfoURL, req.IDToken)

	httpReq, err := http.NewRequestWithContext(c.Request.Context(), "GET", reqURL, nil)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "Failed to create HTTP request for Google tokeninfo", logger.Err(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Внутренняя ошибка сервера"})
		return
	}

	resp, err := client.Do(httpReq)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "Failed to call Google tokeninfo API", logger.Err(err))
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Не удалось связаться с сервером Google"})
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		slog.WarnContext(c.Request.Context(), "Google tokeninfo returned non-200 status",
			slog.Int("status", resp.StatusCode),
			slog.String("body", string(bodyBytes)),
		)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Невалидный id_token"})
		return
	}

	var tokenInfo struct {
		Email         string `json:"email"`
		EmailVerified string `json:"email_verified"`
		Name          string `json:"name"`
		Error         string `json:"error"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&tokenInfo); err != nil {
		slog.ErrorContext(c.Request.Context(), "Failed to decode Google tokeninfo response", logger.Err(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Ошибка обработки ответа от Google"})
		return
	}

	if tokenInfo.Error != "" {
		slog.WarnContext(c.Request.Context(), "Google tokeninfo returned error", slog.String("google_error", tokenInfo.Error))
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Невалидный id_token"})
		return
	}

	if tokenInfo.EmailVerified != "true" || tokenInfo.Email == "" {
		slog.WarnContext(c.Request.Context(), "Google email not verified or empty", slog.String("email_verified", tokenInfo.EmailVerified))
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Email не подтвержден в Google"})
		return
	}

	createdUser, err := h.authService.CreateUserFromGoogle(c.Request.Context(), tokenInfo.Email, tokenInfo.Name)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "Failed to create user from Google (mobile)", logger.Err(err), slog.String("email", tokenInfo.Email))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Не удалось войти через Google"})
		return
	}

	if h.sessionStore != nil {
		session, _ := h.sessionStore.Get(c.Request, "auth-session")
		if session != nil {
			session.Values["user_id"] = createdUser.ID
			session.Values["login_time"] = time.Now().Unix()
			if err := h.sessionStore.Save(c.Request, c.Writer, session); err != nil {
				slog.ErrorContext(c.Request.Context(), "Failed to save session (mobile)", logger.Err(err))
			}
		}
	}

	var secret string
	if h.config != nil {
		secret = h.config.JWTSecret
	}
	accessToken, refreshToken, err := security.GenerateJWTTokens(createdUser, secret)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "Failed to generate JWT tokens (mobile)", logger.Err(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Не удалось создать токены авторизации"})
		return
	}

	slog.InfoContext(c.Request.Context(), "Google mobile login successful",
		slog.String("email", createdUser.Email),
		slog.String("ip", c.ClientIP()),
	)

	response := LoginResponse{
		User:         *createdUser,
		Message:      "Login successful",
		Token:        accessToken,
		RefreshToken: refreshToken,
	}
	c.JSON(http.StatusOK, response)
}

// UserLoginHandler обрабатывает логин по email/username и паролю
func (h *Handler) UserLoginHandler(c *gin.Context) {
	var loginReq struct {
		Login    string `json:"login"`
		Email    string `json:"email"`
		Password string `json:"password" binding:"required"`
	}

	if err := c.ShouldBindJSON(&loginReq); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Логин (или email) и пароль обязательны"})
		return
	}

	identifier := strings.TrimSpace(loginReq.Login)
	if identifier == "" {
		identifier = strings.TrimSpace(loginReq.Email)
	}

	if identifier == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Логин (или email) не может быть пустым"})
		return
	}

	user, err := h.authService.AuthenticateUser(c.Request.Context(), identifier, loginReq.Password)
	if err != nil {
		var domErr *domain.DomainError
		switch {
		case errors.Is(err, domain.ErrRateLimited):
			c.JSON(http.StatusTooManyRequests, gin.H{"error": "Слишком много попыток входа"})
		case errors.Is(err, domain.ErrValidation) && errors.As(err, &domErr):
			c.JSON(http.StatusBadRequest, gin.H{"error": domErr.Message})
		default:
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Неверные учетные данные"})
		}
		return
	}

	var csrfToken string
	if h.authService != nil {
		if tok, err := h.authService.GenerateCSRFToken(c.Request.Context(), &user.ID); err == nil {
			csrfToken = tok
		}
	}

	if h.sessionStore != nil {
		session, _ := h.sessionStore.Get(c.Request, "auth-session")
		if session != nil {
			session.Values["user_id"] = user.ID
			session.Values["login_time"] = time.Now().Unix()
			if csrfToken != "" {
				session.Values["csrf_token"] = csrfToken
			}
			if err := h.sessionStore.Save(c.Request, c.Writer, session); err != nil {
				slog.ErrorContext(c.Request.Context(), "Failed to save session", logger.Err(err))
				c.JSON(http.StatusInternalServerError, gin.H{"error": "Не удалось создать сессию"})
				return
			}
		}
	}

	if csrfToken != "" {
		c.Header("X-CSRF-Token", csrfToken)
	}

	var secret string
	if h.config != nil {
		secret = h.config.JWTSecret
	}
	accessToken, refreshToken, err := security.GenerateJWTTokens(user, secret)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "Failed to generate JWT tokens", logger.Err(err))
		accessToken = ""
		refreshToken = ""
	}

	response := LoginResponse{
		User:         *user,
		Message:      "Login successful",
		Token:        accessToken,
		RefreshToken: refreshToken,
		CSRFToken:    csrfToken,
	}
	c.JSON(http.StatusOK, response)
}

// LogoutHandler завершает сессию пользователя
func (h *Handler) LogoutHandler(c *gin.Context) {
	var userEmail string
	if user, exists := c.Get("user"); exists {
		if u, ok := user.(domain.User); ok {
			userEmail = u.Email
		}
	}

	var userID int64
	if h.sessionStore != nil {
		session, err := h.sessionStore.Get(c.Request, "auth-session")
		if err != nil {
			slog.WarnContext(c.Request.Context(), "Failed to get session during logout", logger.Err(err), slog.String("ip", c.ClientIP()))
		}
		if session != nil {
			if val, ok := session.Values["user_id"]; ok {
				userID, _ = security.GetUserIDFromSessionValue(val)
			}
			session.Values = make(map[interface{}]interface{})
			session.Options.MaxAge = -1
			if err := h.sessionStore.Save(c.Request, c.Writer, session); err != nil {
				slog.WarnContext(c.Request.Context(), "Failed to save session during logout", logger.Err(err), slog.String("ip", c.ClientIP()))
			}
		}
	}

	if userID != 0 {
		if err := h.authService.Logout(c.Request.Context(), userID); err != nil {
			slog.WarnContext(c.Request.Context(), "Failed to logout user", logger.Err(err), slog.Int64("user_id", userID))
		}
	}

	slog.InfoContext(c.Request.Context(), "User logged out",
		slog.String("email", userEmail),
		slog.String("ip", c.ClientIP()),
	)
	c.JSON(http.StatusOK, gin.H{"message": "Выход выполнен успешно"})
}

// GetCurrentUserHandler возвращает данные текущего аутентифицированного пользователя
func (h *Handler) GetCurrentUserHandler(c *gin.Context) {
	c.Header("Cache-Control", "private, no-cache")

	authHeader := c.GetHeader("Authorization")
	if strings.HasPrefix(authHeader, "Bearer ") {
		tokenString := strings.TrimPrefix(authHeader, "Bearer ")
		var secret string
		if h.config != nil {
			secret = h.config.JWTSecret
		}
		claims, err := security.ValidateJWTToken(tokenString, secret)
		if err != nil {
			slog.WarnContext(c.Request.Context(), "GetCurrentUserHandler: invalid JWT token", logger.Err(err))
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Недействительный токен"})
			return
		}
		user, err := h.authService.GetCurrentUser(c.Request.Context(), claims.UserID)
		if err != nil {
			slog.ErrorContext(c.Request.Context(), "GetCurrentUserHandler: user not found by JWT claims", logger.Err(err), slog.Int64("user_id", claims.UserID))
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Пользователь не найден"})
			return
		}
		c.JSON(http.StatusOK, user)
		return
	}

	if h.sessionStore == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Не аутентифицирован"})
		return
	}

	session, err := h.sessionStore.Get(c.Request, "auth-session")
	if err != nil {
		slog.WarnContext(c.Request.Context(), "Failed to get session", logger.Err(err))
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Неверный сеанс"})
		return
	}

	userID, ok := security.GetUserIDFromSessionValue(session.Values["user_id"])
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Не аутентифицирован"})
		return
	}

	if loginTime, ok := session.Values["login_time"].(int64); ok {
		if time.Now().Unix()-loginTime > 86400*30 {
			slog.WarnContext(c.Request.Context(), "Session expired", slog.Int64("user_id", userID))
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Сеанс истек, пожалуйста, войдите снова"})
			return
		}
	}

	user, err := h.authService.GetCurrentUser(c.Request.Context(), userID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "Failed to get current user", logger.Err(err), slog.Int64("user_id", userID))
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Пользователь не найден"})
		return
	}

	c.JSON(http.StatusOK, user)
}

// GetCSRFTokenHandler выдает или обновляет CSRF токен для клиента
func (h *Handler) GetCSRFTokenHandler(c *gin.Context) {
	userID, _ := h.getSessionAuthInfo(c.Request)

	token, err := h.authService.GenerateCSRFToken(c.Request.Context(), userID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "Failed to generate CSRF token", logger.Err(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Не удалось сгенерировать токен CSRF"})
		return
	}

	if h.sessionStore != nil {
		session, _ := h.sessionStore.Get(c.Request, "auth-session")
		if session != nil {
			session.Values["csrf_token"] = token
			if err := h.sessionStore.Save(c.Request, c.Writer, session); err != nil {
				slog.ErrorContext(c.Request.Context(), "Failed to save CSRF token in session", logger.Err(err))
				c.JSON(http.StatusInternalServerError, gin.H{"error": "Не удалось сохранить токен CSRF"})
				return
			}
		}
	}

	c.Header("Cache-Control", "no-store")
	c.Header("X-CSRF-Token", token)
	c.JSON(http.StatusOK, gin.H{"csrf_token": token})
}

// RefreshTokenHandler обновляет access/refresh пару по действующему refresh токену
func (h *Handler) RefreshTokenHandler(c *gin.Context) {
	var req struct {
		RefreshToken string `json:"refresh_token" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "refresh_token обязателен"})
		return
	}

	var secret string
	if h.config != nil {
		secret = h.config.JWTSecret
	}

	userID, err := security.ValidateRefreshToken(req.RefreshToken, secret)
	if err != nil {
		slog.WarnContext(c.Request.Context(), "RefreshTokenHandler: invalid refresh token", logger.Err(err))
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Недействительный refresh token"})
		return
	}

	user, err := h.authService.GetCurrentUser(c.Request.Context(), userID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "RefreshTokenHandler: user not found", logger.Err(err), slog.Int64("user_id", userID))
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Пользователь не найден"})
		return
	}

	accessToken, refreshToken, err := security.GenerateJWTTokens(user, secret)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "RefreshTokenHandler: failed to generate tokens", logger.Err(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Не удалось обновить токен"})
		return
	}

	slog.InfoContext(c.Request.Context(), "JWT tokens refreshed", slog.Int64("user_id", userID))
	c.JSON(http.StatusOK, gin.H{
		"token":         accessToken,
		"refresh_token": refreshToken,
		"user":          user,
	})
}

// VerifyAuthHandler используется Traefik ForwardAuth для верификации запросов на ingress шлюзе
func (h *Handler) VerifyAuthHandler(c *gin.Context) {
	val, exists := c.Get("user")
	if !exists {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}

	user, ok := val.(domain.User)
	if !ok {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}

	c.Header("X-User-ID", strconv.FormatInt(user.ID, 10))
	c.Header("X-User-Email", user.Email)
	c.Header("X-User-Name", user.Name)
	c.Header("X-User-Role", user.Role)
	c.Status(http.StatusOK)
}
