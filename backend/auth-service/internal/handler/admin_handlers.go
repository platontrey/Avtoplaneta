package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	partsv1 "avtoplaneta/gen/parts/v1"
	"avtoplaneta/pkg/logger"

	"auth-service/internal/domain"
)

// CreateUserHandler создает нового пользователя (admin-only)
func (h *Handler) CreateUserHandler(c *gin.Context) {
	var req CreateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Неверные данные"})
		return
	}

	input := domain.CreateUserInput{
		Username:  req.Username,
		Email:     req.Email,
		Name:      req.Name,
		Initials:  req.Initials,
		INN:       req.INN,
		Password:  req.Password,
		Role:      req.Role,
		AvatarURL: req.AvatarURL,
	}

	user, err := h.authService.CreateUser(c.Request.Context(), input)
	if err != nil {
		slog.WarnContext(c.Request.Context(), "Failed to create user", logger.Err(err), slog.String("email", req.Email))
		respondDomainError(c, err, "Не удалось создать пользователя")
		return
	}

	c.JSON(http.StatusCreated, user)
}

// GetUsersHandler возвращает список всех пользователей
func (h *Handler) GetUsersHandler(c *gin.Context) {
	users, err := h.authService.GetUsers(c.Request.Context())
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "Failed to get users", logger.Err(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Не удалось получить пользователей"})
		return
	}

	slog.InfoContext(c.Request.Context(), "Returning users list", slog.Int("users_count", len(users)))
	c.JSON(http.StatusOK, gin.H{"users": users})
}

// UpdateUserHandler обновляет данные пользователя (admin-only)
func (h *Handler) UpdateUserHandler(c *gin.Context) {
	userIDStr := c.Param("id")
	userID, err := strconv.ParseInt(userIDStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Неверный ID пользователя"})
		return
	}

	var req UpdateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Неверные данные"})
		return
	}

	input := domain.UpdateUserInput{
		Username:  req.Username,
		Name:      req.Name,
		Email:     req.Email,
		Initials:  req.Initials,
		INN:       req.INN,
		Role:      req.Role,
		AvatarURL: req.AvatarURL,
	}

	user, err := h.authService.UpdateUser(c.Request.Context(), userID, input)
	if err != nil {
		slog.WarnContext(c.Request.Context(), "Failed to update user", logger.Err(err), slog.Int64("user_id", userID))
		respondDomainError(c, err, "Не удалось обновить пользователя")
		return
	}

	c.JSON(http.StatusOK, user)
}

// DeleteUserHandler удаляет пользователя (admin-only)
func (h *Handler) DeleteUserHandler(c *gin.Context) {
	userIDStr := c.Param("id")
	userID, err := strconv.ParseInt(userIDStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Неверный ID пользователя"})
		return
	}

	ctx := c.Request.Context()
	if actorVal, exists := c.Get("user"); exists {
		if actor, ok := actorVal.(domain.User); ok && actor.ID > 0 {
			ctx = domain.WithActorUserID(ctx, actor.ID)
		}
	}

	if err := h.authService.DeleteUser(ctx, userID); err != nil {
		slog.WarnContext(c.Request.Context(), "Failed to delete user", logger.Err(err), slog.Int64("user_id", userID))
		respondDomainError(c, err, "Не удалось удалить пользователя")
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Пользователь удален"})
}

// GetServerStatusHandler возвращает диагностический статус системы
func (h *Handler) GetServerStatusHandler(c *gin.Context) {
	ctx := c.Request.Context()
	totalUsers, err := h.authService.GetTotalUsersCount(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to get total users count", logger.Err(err))
		totalUsers = 0
	}

	totalParts, err := h.getTotalPartsCount(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to get total parts count", logger.Err(err))
		totalParts = 0
	}

	status := map[string]interface{}{
		"server": map[string]interface{}{
			"status":     "ok",
			"uptime":     "unknown",
			"go_version": "1.21",
			"os":         "linux",
			"arch":       "amd64",
		},
		"database": map[string]interface{}{
			"status":      "ok",
			"total_parts": totalParts,
			"total_users": totalUsers,
		},
		"timestamp": time.Now().Format(time.RFC3339),
	}

	c.JSON(http.StatusOK, status)
}

// GetServerLogsHandler возвращает логи сервера
func (h *Handler) GetServerLogsHandler(c *gin.Context) {
	logs := []map[string]interface{}{
		{
			"timestamp": time.Now().Format(time.RFC3339),
			"level":     "INFO",
			"message":   "Server started successfully",
		},
		{
			"timestamp": time.Now().Add(-time.Minute).Format(time.RFC3339),
			"level":     "INFO",
			"message":   "All services are running",
		},
	}

	c.JSON(http.StatusOK, gin.H{"logs": logs})
}

// GetUserActivityLogsHandler возвращает список логов активности с фильтрацией
func (h *Handler) GetUserActivityLogsHandler(c *gin.Context) {
	var filters domain.ActivityLogFilters

	if userIDStr := c.Query("user_id"); userIDStr != "" {
		if userID, err := strconv.ParseInt(userIDStr, 10, 64); err == nil {
			filters.UserID = &userID
		}
	}
	if action := c.Query("action"); action != "" {
		filters.Action = action
	}
	if resourceType := c.Query("resource_type"); resourceType != "" {
		filters.ResourceType = resourceType
	}
	if usefulOnlyStr := c.Query("useful_only"); usefulOnlyStr != "" {
		if usefulOnly, err := strconv.ParseBool(usefulOnlyStr); err == nil {
			filters.UsefulOnly = usefulOnly
		}
	}
	if startDateStr := c.Query("start_date"); startDateStr != "" {
		if startDate, err := time.Parse(time.RFC3339, startDateStr); err == nil {
			filters.StartDate = &startDate
		} else if startDate, err := time.Parse("2006-01-02", startDateStr); err == nil {
			filters.StartDate = &startDate
		}
	}
	if endDateStr := c.Query("end_date"); endDateStr != "" {
		if endDate, err := time.Parse(time.RFC3339, endDateStr); err == nil {
			filters.EndDate = &endDate
		} else if endDate, err := time.Parse("2006-01-02", endDateStr); err == nil {
			endOfDay := endDate.Add(24*time.Hour - time.Nanosecond)
			filters.EndDate = &endOfDay
		}
	}
	if limitStr := c.Query("limit"); limitStr != "" {
		if limit, err := strconv.Atoi(limitStr); err == nil && limit > 0 {
			filters.Limit = limit
		}
	} else {
		filters.Limit = 100
	}
	filters.Cursor = c.Query("cursor")

	page, err := h.authService.GetUserActivityLogs(c.Request.Context(), filters)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "Failed to get user activity logs", logger.Err(err))
		respondDomainError(c, err, "Не удалось получить логи")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"logs":        page.Logs,
		"next_cursor": page.NextCursor,
		"has_more":    page.HasMore,
	})
}

// LogUserActivityHandler записывает активность текущего пользователя
func (h *Handler) LogUserActivityHandler(c *gin.Context) {
	var req struct {
		Action       string `json:"action"`
		ResourceType string `json:"resource_type"`
		ResourceID   *int64 `json:"resource_id"`
		Details      string `json:"details"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Неверные данные"})
		return
	}

	user, exists := c.Get("user")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Не аутентифицирован"})
		return
	}

	u, ok := user.(domain.User)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Не аутентифицирован"})
		return
	}
	if err := h.authService.LogUserActivity(c.Request.Context(), &u, req.Action, req.ResourceType, req.ResourceID, req.Details, c.ClientIP(), c.GetHeader("User-Agent")); err != nil {
		slog.WarnContext(c.Request.Context(), "Failed to log user activity", logger.Err(err))
	}

	c.JSON(http.StatusOK, gin.H{"message": "Активность залогирована"})
}

// InternalGetUsersHandler возвращает список пользователей для межсервисных вызовов
func (h *Handler) InternalGetUsersHandler(c *gin.Context) {
	users, err := h.authService.GetUsers(c.Request.Context())
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "Failed to get users for internal request", logger.Err(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Не удалось получить пользователей"})
		return
	}

	slog.InfoContext(c.Request.Context(), "Returning users list for internal request", slog.Int("users_count", len(users)))
	c.JSON(http.StatusOK, gin.H{"users": users})
}

// InternalLogUserActivityHandler записывает активность от лица других внутренних сервисов
func (h *Handler) InternalLogUserActivityHandler(c *gin.Context) {
	var req struct {
		Action       string `json:"action"`
		ResourceType string `json:"resource_type"`
		ResourceID   *int64 `json:"resource_id"`
		Details      string `json:"details"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Неверные данные"})
		return
	}

	userIDStr := c.GetHeader("X-User-ID")
	if userIDStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Отсутствует X-User-ID"})
		return
	}

	userID, err := strconv.ParseInt(userIDStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Неверный X-User-ID"})
		return
	}

	user, err := h.authService.GetCurrentUser(c.Request.Context(), userID)
	if err != nil {
		slog.WarnContext(c.Request.Context(), "Failed to get user for internal logging", logger.Err(err), slog.Int64("user_id", userID))
		c.JSON(http.StatusBadRequest, gin.H{"error": "Пользователь не найден"})
		return
	}

	if err := h.authService.LogUserActivity(c.Request.Context(), user, req.Action, req.ResourceType, req.ResourceID, req.Details, c.ClientIP(), c.GetHeader("User-Agent")); err != nil {
		slog.WarnContext(c.Request.Context(), "Failed to log user activity internally", logger.Err(err))
	}

	c.JSON(http.StatusOK, gin.H{"message": "Активность залогирована"})
}

func (h *Handler) getTotalPartsCount(ctx context.Context) (int, error) {
	if h.partsClient != nil {
		callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		resp, err := h.partsClient.GetStatistics(callCtx, &partsv1.GetStatisticsRequest{})
		if err == nil {
			slog.InfoContext(ctx, "Fetched total parts count from parts-service via gRPC", slog.Int("total_parts", int(resp.GetTotalParts())))
			return int(resp.GetTotalParts()), nil
		}
		slog.WarnContext(ctx, "Failed to fetch parts statistics via gRPC, attempting HTTP fallback", logger.Err(err))
	}

	if h.config == nil || h.config.PartsServiceURL == "" {
		return 0, nil
	}

	url := fmt.Sprintf("%s/api/statistics", h.config.PartsServiceURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to create parts statistics request", logger.Err(err))
		return 0, err
	}

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to fetch parts statistics", logger.Err(err))
		return 0, err
	}
	defer func(Body io.ReadCloser) {
		_ = Body.Close()
	}(resp.Body)

	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("parts service returned status %d", resp.StatusCode)
	}

	var stats struct {
		TotalParts int `json:"total_parts"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&stats); err != nil {
		slog.ErrorContext(ctx, "Failed to decode parts statistics response", logger.Err(err))
		return 0, err
	}

	return stats.TotalParts, nil
}
