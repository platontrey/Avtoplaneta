package handler

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"avtoplaneta/pkg/logger"
	"messaging-service/internal/domain"
)

// Messages
func (h *Handler) getMessages(c *gin.Context) {
	ctx := c.Request.Context()
	userIDInt, ok := parseUserID(c)
	if !ok {
		return
	}

	conversationID := c.Param("id")
	conversationIDInt, err := strconv.ParseInt(conversationID, 10, 64)
	if err != nil || conversationIDInt <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid conversation ID"})
		return
	}

	messages, err := h.svc.GetMessages(ctx, conversationIDInt, userIDInt)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": "Conversation not found"})
		case errors.Is(err, domain.ErrAccessDenied):
			c.JSON(http.StatusForbidden, gin.H{"error": "Access denied"})
		default:
			slog.ErrorContext(ctx, "Failed to fetch messages", logger.Err(err), slog.Int64("conversation_id", conversationIDInt))
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch messages"})
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"messages": messages})
}

func (h *Handler) sendMessage(c *gin.Context) {
	ctx := c.Request.Context()
	userIDInt, ok := parseUserID(c)
	if !ok {
		return
	}

	conversationID := c.Param("id")
	conversationIDInt, err := strconv.ParseInt(conversationID, 10, 64)
	if err != nil || conversationIDInt <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid conversation ID"})
		return
	}

	var req struct {
		Content     string   `json:"content"`
		Attachments []string `json:"attachments,omitempty"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request"})
		return
	}

	if req.Content == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Message content is required"})
		return
	}

	msg, err := h.svc.SendMessage(ctx, conversationIDInt, userIDInt, req.Content, req.Attachments)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": "Conversation not found"})
		case errors.Is(err, domain.ErrAccessDenied):
			c.JSON(http.StatusForbidden, gin.H{"error": "Access denied"})
		default:
			RecordDBError("create_message", "messaging-service")
			slog.ErrorContext(ctx, "Failed to create message", logger.Err(err), slog.Int64("conversation_id", conversationIDInt))
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to send message"})
		}
		return
	}

	if h.hub != nil {
		if conv, convErr := h.svc.GetConversation(ctx, conversationIDInt, userIDInt); convErr == nil && conv != nil {
			if !h.hub.Broadcast(BroadcastMessage{
				Participants: conv.Participants,
				Payload: map[string]interface{}{
					"event": "new_message",
					"data":  msg,
				},
			}) {
				slog.WarnContext(ctx, "WebSocket broadcast channel full, dropping real-time notification", slog.Int64("conversation_id", conversationIDInt))
			}
		}
	}

	RecordBusinessOperation("send_message", "messaging-service", "success")
	c.JSON(http.StatusCreated, msg)
}

func (h *Handler) sendVoiceMessage(c *gin.Context) {
	ctx := c.Request.Context()
	userIDInt, ok := parseUserID(c)
	if !ok {
		return
	}

	conversationID := c.Param("id")
	conversationIDInt, err := strconv.ParseInt(conversationID, 10, 64)
	if err != nil || conversationIDInt <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid conversation ID"})
		return
	}

	conv, err := h.svc.GetConversation(ctx, conversationIDInt, userIDInt)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": "Conversation not found"})
		case errors.Is(err, domain.ErrAccessDenied):
			c.JSON(http.StatusForbidden, gin.H{"error": "Access denied"})
		default:
			slog.ErrorContext(ctx, "Failed to verify conversation access", logger.Err(err), slog.Int64("conversation_id", conversationIDInt))
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to send voice message"})
		}
		return
	}

	file, err := c.FormFile("voice")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Voice file is required"})
		return
	}

	if err := os.MkdirAll("./uploads", 0755); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create uploads directory"})
		return
	}

	ext := strings.ToLower(filepath.Ext(file.Filename))
	switch ext {
	case ".wav", ".ogg", ".mp3", ".m4a", ".webm":
	default:
		ext = ".wav"
	}
	filename := fmt.Sprintf("voice_%d_%d%s", conversationIDInt, time.Now().UnixNano(), ext)
	filePath := filepath.Join("./uploads", filename)

	if err := c.SaveUploadedFile(file, filePath); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save voice file"})
		return
	}

	baseURL := "/api/v1/messaging"
	if h.cfg != nil && strings.TrimSpace(h.cfg.MessagingServiceURL) != "" {
		baseURL = strings.TrimRight(strings.TrimSpace(h.cfg.MessagingServiceURL), "/")
	}
	voiceURL := fmt.Sprintf("%s/uploads/%s", baseURL, filename)

	msg, err := h.svc.SendVoiceMessage(ctx, conversationIDInt, userIDInt, voiceURL)
	if err != nil {
		_ = os.Remove(filePath)
		switch {
		case errors.Is(err, domain.ErrNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": "Conversation not found"})
		case errors.Is(err, domain.ErrAccessDenied):
			c.JSON(http.StatusForbidden, gin.H{"error": "Access denied"})
		default:
			RecordDBError("create_voice_message", "messaging-service")
			slog.ErrorContext(ctx, "Failed to save voice message record", logger.Err(err), slog.Int64("conversation_id", conversationIDInt))
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to send voice message"})
		}
		return
	}

	if h.hub != nil && conv != nil {
		if !h.hub.Broadcast(BroadcastMessage{
			Participants: conv.Participants,
			Payload: map[string]interface{}{
				"event": "new_message",
				"data":  msg,
			},
		}) {
			slog.WarnContext(ctx, "WebSocket broadcast channel full, dropping real-time notification", slog.Int64("conversation_id", conversationIDInt))
		}
	}

	RecordBusinessOperation("send_voice_message", "messaging-service", "success")
	c.JSON(http.StatusCreated, msg)
}

func (h *Handler) deleteMessage(c *gin.Context) {
	ctx := c.Request.Context()
	userIDInt, ok := parseUserID(c)
	if !ok {
		return
	}

	messageID := c.Param("id")
	messageIDInt, err := strconv.ParseInt(messageID, 10, 64)
	if err != nil || messageIDInt <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid message ID"})
		return
	}

	if err := h.svc.DeleteMessage(ctx, messageIDInt, userIDInt); err != nil {
		switch {
		case errors.Is(err, domain.ErrNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": "Message not found"})
		case errors.Is(err, domain.ErrAccessDenied):
			c.JSON(http.StatusForbidden, gin.H{"error": "Access denied"})
		default:
			slog.ErrorContext(ctx, "Failed to delete message", logger.Err(err), slog.Int64("message_id", messageIDInt))
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete message"})
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Message deleted"})
}

func (h *Handler) markMessageRead(c *gin.Context) {
	ctx := c.Request.Context()
	userIDInt, ok := parseUserID(c)
	if !ok {
		return
	}

	messageID := c.Param("id")
	messageIDInt, err := strconv.ParseInt(messageID, 10, 64)
	if err != nil || messageIDInt <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid message ID"})
		return
	}

	if err := h.svc.MarkMessageRead(ctx, messageIDInt, userIDInt); err != nil {
		switch {
		case errors.Is(err, domain.ErrNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": "Message not found"})
		case errors.Is(err, domain.ErrAccessDenied):
			c.JSON(http.StatusForbidden, gin.H{"error": "Access denied"})
		default:
			slog.ErrorContext(ctx, "Failed to mark message read", logger.Err(err), slog.Int64("message_id", messageIDInt))
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to mark message as read"})
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Message marked as read"})
}

// Reactions
func (h *Handler) addReaction(c *gin.Context) {
	ctx := c.Request.Context()
	userIDInt, ok := parseUserID(c)
	if !ok {
		return
	}

	messageID := c.Param("id")
	messageIDInt, err := strconv.ParseInt(messageID, 10, 64)
	if err != nil || messageIDInt <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid message ID"})
		return
	}

	var req struct {
		Emoji string `json:"emoji"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request"})
		return
	}
	if strings.TrimSpace(req.Emoji) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Emoji is required"})
		return
	}

	reaction, err := h.svc.AddReaction(ctx, messageIDInt, userIDInt, req.Emoji)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": "Message not found"})
		case errors.Is(err, domain.ErrAccessDenied):
			c.JSON(http.StatusForbidden, gin.H{"error": "Access denied"})
		case errors.Is(err, domain.ErrInvalidInput):
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid reaction"})
		default:
			slog.ErrorContext(ctx, "Failed to add reaction", logger.Err(err), slog.Int64("message_id", messageIDInt))
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to add reaction"})
		}
		return
	}

	c.JSON(http.StatusCreated, reaction)
}

func (h *Handler) removeReaction(c *gin.Context) {
	ctx := c.Request.Context()
	userIDInt, ok := parseUserID(c)
	if !ok {
		return
	}

	reactionID := c.Param("reactionId")
	reactionIDInt, err := strconv.ParseInt(reactionID, 10, 64)
	if err != nil || reactionIDInt <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid reaction ID"})
		return
	}

	if err := h.svc.RemoveReaction(ctx, reactionIDInt, userIDInt); err != nil {
		switch {
		case errors.Is(err, domain.ErrNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": "Reaction not found"})
		case errors.Is(err, domain.ErrAccessDenied):
			c.JSON(http.StatusForbidden, gin.H{"error": "Access denied"})
		default:
			slog.ErrorContext(ctx, "Failed to remove reaction", logger.Err(err), slog.Int64("reaction_id", reactionIDInt))
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to remove reaction"})
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Reaction removed"})
}
