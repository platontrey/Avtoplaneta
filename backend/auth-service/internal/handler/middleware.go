package handler

import (
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"auth-service/internal/domain"
	"auth-service/internal/security"
	"avtoplaneta/pkg/constants"
)

func isInternalIP(ipStr string) bool {
	trimmed := strings.Trim(strings.TrimSpace(ipStr), "[]")
	if trimmed == "" {
		return false
	}
	addr, err := netip.ParseAddr(trimmed)
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	return addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast()
}

// CORSMiddleware настраивает CORS заголовки
func (h *Handler) CORSMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		var allowedOrigins []string
		if h.config != nil && h.config.AllowedOrigins != "" {
			allowedOrigins = strings.Split(h.config.AllowedOrigins, ",")
			for i := range allowedOrigins {
				allowedOrigins[i] = strings.TrimSpace(allowedOrigins[i])
			}
		} else {
			allowedOrigins = []string{
				"http://localhost:5173",
				"http://192.168.1.63:5173",
				"http://192.168.56.1:5173",
				"http://192.168.51.2:5173",
				"https://avtoplaneta70.ru",
				"https://www.avtoplaneta70.ru",
				"https://backend-server.ru",
				"https://www.backend-server.ru",
				"https://192.168.1.108",
			}
		}

		origin := c.GetHeader("Origin")
		for _, o := range allowedOrigins {
			if o == origin {
				c.Header("Access-Control-Allow-Origin", origin)
				break
			}
		}
		c.Header("Access-Control-Allow-Credentials", "true")
		c.Header("Access-Control-Allow-Headers", "Content-Type, Content-Length, Accept-Encoding, X-CSRF-Token, Authorization")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	}
}

// AuthMiddleware проверяет аутентификацию по Bearer JWT токену или сессионной cookie
func (h *Handler) AuthMiddleware(c *gin.Context) {
	// 1. Проверяем заголовок Authorization (JWT Bearer токен от мобильного приложения / API-клиентов)
	authHeader := c.GetHeader("Authorization")
	if strings.HasPrefix(authHeader, "Bearer ") {
		tokenString := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
		var secret string
		if h.config != nil && h.config.JWTSecret != "" {
			secret = h.config.JWTSecret
		}

		claims, err := security.ValidateJWTToken(tokenString, secret)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Недействительный токен"})
			c.Abort()
			return
		}

		if h.userRepo == nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Хранилище пользователей не инициализировано"})
			c.Abort()
			return
		}

		user, err := h.userRepo.FindByID(c.Request.Context(), claims.UserID)
		if err != nil || user == nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Пользователь не найден"})
			c.Abort()
			return
		}

		if claims.TokenVersion != user.EffectiveTokenVersion() {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Токен отозван"})
			c.Abort()
			return
		}

		c.Set("user", *user)
		c.Set("user_email", user.Email)
		c.Next()
		return
	}

	// 2. Проверяем cookie сессии
	if h.sessionStore == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Требуется аутентификация"})
		c.Abort()
		return
	}

	session, err := h.sessionStore.Get(c.Request, "auth-session")
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Неверный сеанс"})
		c.Abort()
		return
	}

	val, ok := session.Values["user_id"]
	if !ok || val == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Требуется аутентификация"})
		c.Abort()
		return
	}

	userID, ok := security.GetUserIDFromSessionValue(val)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Требуется аутентификация"})
		c.Abort()
		return
	}

	if loginTime, ok := session.Values["login_time"].(int64); ok {
		if time.Now().Unix()-loginTime > 86400*30 {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Сеанс истек, пожалуйста, войдите снова"})
			c.Abort()
			return
		}
	}

	if h.userRepo == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Хранилище пользователей не инициализировано"})
		c.Abort()
		return
	}

	user, err := h.userRepo.FindByID(c.Request.Context(), userID)
	if err != nil || user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Неверный сеанс"})
		c.Abort()
		return
	}

	if sessionVer, hasVer := security.GetUserIDFromSessionValue(session.Values["token_version"]); hasVer && sessionVer != user.EffectiveTokenVersion() {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Сессия отозвана"})
		c.Abort()
		return
	}

	c.Set("user", *user)
	c.Set("user_email", user.Email)
	c.Next()
}

// InternalOnlyMiddleware ограничивает доступ только запросам с loopback или приватной подсети (Docker)
func (h *Handler) InternalOnlyMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		clientIP := c.ClientIP()
		if !isInternalIP(clientIP) {
			slog.WarnContext(c.Request.Context(), "Access denied to internal endpoint", slog.String("ip", clientIP))
			c.JSON(http.StatusForbidden, gin.H{"error": "Доступ запрещен"})
			c.Abort()
			return
		}
		c.Next()
	}
}

// CSRFMiddleware проверяет токен CSRF для модифицирующих HTTP методов
func (h *Handler) CSRFMiddleware(c *gin.Context) {
	if c.Request.Method == http.MethodGet || c.Request.Method == http.MethodHead || c.Request.Method == http.MethodOptions {
		c.Next()
		return
	}

	path := c.Request.URL.Path
	if path == "/auth/login" || path == "/auth/logout" || path == "/auth/refresh" || strings.HasPrefix(path, "/auth/google") {
		c.Next()
		return
	}

	// Пропуск CSRF только при непустом Bearer токене (AuthMiddleware отвергнет сессию при наличии заголовка Authorization: Bearer)
	if authHeader := c.GetHeader("Authorization"); strings.HasPrefix(authHeader, "Bearer ") &&
		strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer ")) != "" {
		c.Next()
		return
	}

	if strings.HasPrefix(path, "/internal/") {
		c.Next()
		return
	}

	if (path == "/admin/user-activity-logs" || path == "/api/admin/user-activity-logs" || path == "/api/v1/admin/user-activity-logs") && isInternalIP(c.ClientIP()) {
		c.Next()
		return
	}

	token := c.GetHeader("X-CSRF-Token")
	if token == "" {
		token = c.PostForm("csrf_token")
	}

	if token == "" {
		c.JSON(http.StatusForbidden, gin.H{"error": "Требуется токен CSRF"})
		c.Abort()
		return
	}

	userID, sessionToken := h.getSessionAuthInfo(c.Request)

	if h.csrfManager != nil && !h.csrfManager.ValidateToken(userID, sessionToken, token) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Неверный токен CSRF"})
		c.Abort()
		return
	}

	c.Next()
}

// RequireRole проверяет, что пользователь имеет указанную роль или является admin
func (h *Handler) RequireRole(requiredRole string) gin.HandlerFunc {
	return func(c *gin.Context) {
		userVal, exists := c.Get("user")
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Не аутентифицирован"})
			c.Abort()
			return
		}

		userObj, ok := userVal.(domain.User)
		if !ok {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Не аутентифицирован"})
			c.Abort()
			return
		}

		if userObj.Role != requiredRole && userObj.Role != constants.RoleAdmin {
			c.JSON(http.StatusForbidden, gin.H{"error": "Недостаточно прав для выполнения этой операции"})
			c.Abort()
			return
		}

		c.Next()
	}
}

// RequireMinRole проверяет иерархический минимальный уровень роли (operator < manager < admin)
func (h *Handler) RequireMinRole(minRole string) gin.HandlerFunc {
	roleHierarchy := map[string]int{
		constants.RoleOperator: 1,
		constants.RoleManager:  2,
		constants.RoleAdmin:    3,
	}

	return func(c *gin.Context) {
		userVal, exists := c.Get("user")
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Не аутентифицирован"})
			c.Abort()
			return
		}

		userObj, ok := userVal.(domain.User)
		if !ok {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Не аутентифицирован"})
			c.Abort()
			return
		}

		userLevel := roleHierarchy[userObj.Role]
		requiredLevel := roleHierarchy[minRole]

		if userLevel < requiredLevel {
			c.JSON(http.StatusForbidden, gin.H{"error": "Недостаточно прав для выполнения этой операции"})
			c.Abort()
			return
		}

		c.Next()
	}
}
