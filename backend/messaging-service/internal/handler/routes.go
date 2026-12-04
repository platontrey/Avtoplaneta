package handler

import (
	"github.com/gin-gonic/gin"

	"avtoplaneta/pkg/constants"
	"avtoplaneta/pkg/ginmw"
	"avtoplaneta/pkg/metrics"
)

// SetupRoutes регистрирует health-проверки, метрики и REST/WS маршруты messaging-service
func SetupRoutes(r *gin.Engine, h *Handler) {
	h.HealthChecker().RegisterRoutes(r)

	// Add metrics middleware via shared pkg/metrics (с защитой от Cardinality Explosion через c.FullPath())
	r.Use(metrics.GinMiddleware("messaging-service"))

	// Add /metrics endpoint
	r.GET("/metrics", metrics.Handler())

	// Основные v1 маршруты
	RegisterMessagingEndpoints(r.Group("/api/v1/messaging"), h)

	// Legacy-алиасы для обратной совместимости
	RegisterMessagingEndpoints(r.Group("/api/messaging"), h)
}

// RegisterMessagingEndpoints регистрирует защищенные эндпоинты чата и Drom
func RegisterMessagingEndpoints(api *gin.RouterGroup, h *Handler) {
	api.Use(ginmw.RequireAuth())

	// WebSocket
	api.GET("/ws", h.serveWebSocket)

	// Conversations
	api.GET("/conversations", h.getConversations)
	api.POST("/conversations", h.createConversation)
	api.GET("/conversations/:id", h.getConversation)
	api.PUT("/conversations/:id", h.updateConversation)
	api.DELETE("/conversations/:id", h.deleteConversation)
	api.DELETE("/conversations/:id/participants/:userId", h.removeParticipant)
	api.PUT("/conversations/:id/read", h.markConversationRead)

	// Messages
	api.GET("/conversations/:id/messages", h.getMessages)
	api.POST("/conversations/:id/messages", h.sendMessage)
	api.POST("/conversations/:id/messages/voice", h.sendVoiceMessage)
	api.DELETE("/messages/:id", h.deleteMessage)
	api.PUT("/messages/:id/read", h.markMessageRead)

	// Reactions
	api.POST("/messages/:id/reactions", h.addReaction)
	api.DELETE("/messages/:id/reactions/:reactionId", h.removeReaction)

	// Notifications
	api.GET("/notifications", h.getNotifications)
	api.PUT("/notifications/:id/read", h.markNotificationRead)
	api.PUT("/notifications/read-all", h.markAllNotificationsRead)

	// User status
	api.GET("/users/status", h.getUserStatuses)
	api.PUT("/users/status", h.updateUserStatus)

	// Users
	api.GET("/users", h.getUsers)

	// Search
	api.GET("/search", h.searchMessages)

	// Drom (только для администраторов и менеджеров)
	dromGroup := api.Group("/drom")
	dromGroup.Use(ginmw.RequireRole(constants.RoleAdmin, constants.RoleManager))
	dromGroup.GET("/dialogs", h.getDromDialogs)
	dromGroup.GET("/messages", h.getDromMessages)
	dromGroup.POST("/messages", h.sendDromMessage)
	dromGroup.GET("/auth/status", h.getDromAuthStatus)
	dromGroup.POST("/auth/login", h.loginDrom)
	dromGroup.POST("/auth/session", h.saveDromSession)
	dromGroup.POST("/auth/logout", h.logoutDrom)
}
