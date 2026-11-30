package handler

import (
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"avtoplaneta/pkg/logger"
)

// Drom integration
func (h *Handler) getDromDialogs(c *gin.Context) {
	ctx := c.Request.Context()
	dialogs, err := h.svc.GetDromBriefs(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to fetch Drom dialogs", logger.Err(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch Drom dialogs"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"dialogs": dialogs,
	})
}

func (h *Handler) getDromMessages(c *gin.Context) {
	ctx := c.Request.Context()
	dialogID := c.Query("dialog_id")
	if dialogID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "dialog_id parameter is required"})
		return
	}
	messages, dialogMeta, err := h.svc.GetDromMessages(ctx, dialogID)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to fetch Drom messages", logger.Err(err), slog.String("dialog_id", dialogID))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch Drom messages"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"messages": messages,
		"dialog":   dialogMeta,
	})
}

func (h *Handler) sendDromMessage(c *gin.Context) {
	ctx := c.Request.Context()
	var req struct {
		DialogID string `json:"dialog_id"`
		Content  string `json:"content"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request"})
		return
	}

	if req.DialogID == "" || req.Content == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "dialog_id and content required"})
		return
	}

	msg, err := h.svc.SendDromMessage(ctx, req.DialogID, req.Content)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to send Drom message", logger.Err(err), slog.String("dialog_id", req.DialogID))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to send Drom message"})
		return
	}

	c.JSON(http.StatusCreated, msg)
}

func (h *Handler) getDromAuthStatus(c *gin.Context) {
	ctx := c.Request.Context()
	status, err := h.svc.GetDromAuthStatus(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to get Drom auth status", logger.Err(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get Drom auth status"})
		return
	}
	c.JSON(http.StatusOK, status)
}

func (h *Handler) loginDrom(c *gin.Context) {
	ctx := c.Request.Context()
	var req struct {
		Login    string `json:"login"`
		Password string `json:"password"`
		Code     string `json:"code,omitempty"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request payload"})
		return
	}

	if strings.TrimSpace(req.Login) == "" || strings.TrimSpace(req.Password) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Логин и пароль обязательны"})
		return
	}

	res, err := h.svc.LoginDrom(ctx, req.Login, req.Password, req.Code)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to login to Drom", logger.Err(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to login to Drom"})
		return
	}

	c.JSON(http.StatusOK, res)
}

func (h *Handler) saveDromSession(c *gin.Context) {
	ctx := c.Request.Context()
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, 1<<20))
	if err != nil || len(body) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Пустые данные сессии"})
		return
	}

	if err := h.svc.SaveDromSession(ctx, body); err != nil {
		slog.WarnContext(ctx, "Failed to save Drom session", logger.Err(err))
		c.JSON(http.StatusBadRequest, gin.H{"error": "Некорректные или неактивные данные сессии Drom"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Сессия успешно сохранена",
	})
}
