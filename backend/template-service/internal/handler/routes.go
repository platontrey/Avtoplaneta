package handler

import (
	"github.com/gin-gonic/gin"

	"avtoplaneta/pkg/metrics"
)

// SetupRoutes настраивает все маршруты HTTP-сервера
func SetupRoutes(r *gin.Engine, h *Handler) {
	// Базовые middleware
	r.Use(gin.Recovery())
	r.Use(CORSMiddleware())
	r.Use(LoggingMiddleware())
	r.Use(MetricsMiddleware())

	// Регистрация health-проверок (/health, /health/live, /health/ready, /live, /ready)
	h.HealthChecker().RegisterRoutes(r)
	r.GET("/metrics", metrics.Handler())

	// API-роуты v1
	v1 := r.Group("/api/v1")
	{
		items := v1.Group("/items")
		{
			// Публичные read-only маршруты
			items.GET("", h.ListItems)
			items.GET("/:id", h.GetItem)

			// Защищенные маршруты модификации (требуется ForwardAuth)
			protected := items.Group("")
			protected.Use(AuthMiddleware())
			{
				protected.POST("", h.CreateItem)
				protected.PUT("/:id", h.UpdateItem)
				protected.DELETE("/:id", h.DeleteItem)
			}
		}
	}
}
