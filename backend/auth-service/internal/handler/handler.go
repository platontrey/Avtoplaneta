package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	partsv1 "avtoplaneta/gen/parts/v1"
	"avtoplaneta/pkg/health"

	"auth-service/internal/config"
	"auth-service/internal/domain"
	"auth-service/internal/repository"
	"auth-service/internal/security"
	"auth-service/internal/service"
)

// Handler инкапсулирует зависимости для HTTP хэндлеров auth-service
type Handler struct {
	authService  service.AuthService
	sessionStore security.SessionStore
	csrfManager  security.CSRFManager
	userRepo     repository.UserRepository
	config       *config.Config
	partsClient  partsv1.PartsServiceClient
	health       *health.Checker
}

// NewHandler создает новый экземпляр Handler со всеми необходимыми зависимостями
func NewHandler(
	authService service.AuthService,
	sessionStore security.SessionStore,
	csrfManager security.CSRFManager,
	userRepo repository.UserRepository,
	cfg *config.Config,
) *Handler {
	return &Handler{
		authService:  authService,
		sessionStore: sessionStore,
		csrfManager:  csrfManager,
		userRepo:     userRepo,
		config:       cfg,
		health:       health.NewChecker("auth-service"),
	}
}

// HealthChecker возвращает чекер для регистрации readiness/liveness проверок
func (h *Handler) HealthChecker() *health.Checker {
	if h.health == nil {
		h.health = health.NewChecker("auth-service")
	}
	return h.health
}

// SetPartsClient устанавливает gRPC клиент parts-service
func (h *Handler) SetPartsClient(client partsv1.PartsServiceClient) {
	h.partsClient = client
}

func respondDomainError(c *gin.Context, err error, fallbackMsg string) {
	var domErr *domain.DomainError
	if !errors.As(err, &domErr) {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fallbackMsg})
		return
	}

	statusCode := http.StatusBadRequest
	switch {
	case errors.Is(err, domain.ErrValidation):
		statusCode = http.StatusBadRequest
	case errors.Is(err, domain.ErrUnauthorized):
		statusCode = http.StatusUnauthorized
	case errors.Is(err, domain.ErrForbidden):
		statusCode = http.StatusForbidden
	case errors.Is(err, domain.ErrNotFound):
		statusCode = http.StatusNotFound
	case errors.Is(err, domain.ErrConflict):
		statusCode = http.StatusConflict
	case errors.Is(err, domain.ErrRateLimited):
		statusCode = http.StatusTooManyRequests
	}

	c.JSON(statusCode, gin.H{"error": domErr.Message})
}

// getSessionAuthInfo извлекает userID и csrfToken из сессии auth-session
func (h *Handler) getSessionAuthInfo(r *http.Request) (*int64, string) {
	if h.sessionStore == nil {
		return nil, ""
	}
	session, err := h.sessionStore.Get(r, "auth-session")
	if err != nil || session == nil {
		return nil, ""
	}

	var userID *int64
	var sessionToken string

	if val := session.Values["user_id"]; val != nil {
		if uid, ok := security.GetUserIDFromSessionValue(val); ok {
			userID = &uid
		}
	}
	if st, ok := session.Values["csrf_token"].(string); ok {
		sessionToken = st
	}
	return userID, sessionToken
}
