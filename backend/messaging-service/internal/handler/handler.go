package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	authv1 "avtoplaneta/gen/auth/v1"
	"avtoplaneta/pkg/authcontext"
	"avtoplaneta/pkg/health"
	"messaging-service/internal/config"
	"messaging-service/internal/service"
)

// Handler объединяет HTTP-обработчики messaging-service и их зависимости
type Handler struct {
	svc        service.MessagingService
	hub        *Hub
	authClient authv1.AuthServiceClient
	cfg        *config.Config
	health     *health.Checker
}

// NewHandler создает Handler с явным внедрением зависимостей
func NewHandler(svc service.MessagingService, hub *Hub, authClient authv1.AuthServiceClient, cfg *config.Config) *Handler {
	return &Handler{
		svc:        svc,
		hub:        hub,
		authClient: authClient,
		cfg:        cfg,
		health:     health.NewChecker("messaging-service"),
	}
}

// HealthChecker возвращает health.Checker для регистрации проверок БД и Redis
func (h *Handler) HealthChecker() *health.Checker {
	return h.health
}

func parseUserID(c *gin.Context) (int64, bool) {
	user, ok := authcontext.FromRequest(c.Request)
	if !ok || !user.IsAuthenticated() {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return 0, false
	}
	return user.ID, true
}
