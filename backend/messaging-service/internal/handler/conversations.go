package handler

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"avtoplaneta/pkg/logger"
	"messaging-service/internal/domain"
)

func deduplicateParticipantIDs(ids []int64, ensureID int64) []int64 {
	seen := make(map[int64]struct{}, len(ids)+1)
	res := make([]int64, 0, len(ids)+1)
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		res = append(res, id)
	}
	if ensureID > 0 {
		if _, ok := seen[ensureID]; !ok {
			res = append(res, ensureID)
		}
	}
	return res
}

// Conversations
func (h *Handler) getConversations(c *gin.Context) {
	ctx := c.Request.Context()
	userIDInt, ok := parseUserID(c)
	if !ok {
		return
	}

	conversations, err := h.svc.GetConversations(ctx, userIDInt)
	if err != nil {
		RecordDBError("fetch_conversations", "messaging-service")
		slog.ErrorContext(ctx, "Failed to fetch conversations", logger.Err(err), slog.Int64("user_id", userIDInt))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch conversations"})
		return
	}

	c.JSON(http.StatusOK, conversations)
}

func (h *Handler) createConversation(c *gin.Context) {
	ctx := c.Request.Context()
	userIDInt, ok := parseUserID(c)
	if !ok {
		return
	}

	var req struct {
		Participants []int64 `json:"participants"`
		Title        string  `json:"title,omitempty"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request"})
		return
	}

	if len(req.Participants) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "At least one participant required"})
		return
	}

	participants := deduplicateParticipantIDs(req.Participants, userIDInt)

	conv, err := h.svc.CreateConversation(ctx, req.Title, participants)
	if err != nil {
		RecordDBError("create_conversation", "messaging-service")
		slog.ErrorContext(ctx, "Failed to create conversation", logger.Err(err), slog.Int64("user_id", userIDInt))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create conversation"})
		return
	}

	RecordBusinessOperation("create_conversation", "messaging-service", "success")
	c.JSON(http.StatusCreated, conv)
}

func (h *Handler) getConversation(c *gin.Context) {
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
		case errors.Is(err, domain.ErrAccessDenied):
			c.JSON(http.StatusForbidden, gin.H{"error": "Access denied"})
		case errors.Is(err, domain.ErrNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": "Conversation not found"})
		default:
			slog.ErrorContext(ctx, "Failed to get conversation", logger.Err(err), slog.Int64("conversation_id", conversationIDInt))
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch conversation"})
		}
		return
	}

	c.JSON(http.StatusOK, conv)
}

func (h *Handler) updateConversation(c *gin.Context) {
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
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update conversation"})
		}
		return
	}

	var req struct {
		Title        string  `json:"title"`
		Participants []int64 `json:"participants"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request"})
		return
	}

	if req.Participants == nil {
		req.Participants = conv.Participants
	} else {
		req.Participants = deduplicateParticipantIDs(req.Participants, 0)
		if len(req.Participants) == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "At least one participant required"})
			return
		}
	}

	updated, err := h.svc.UpdateConversation(ctx, conversationIDInt, req.Title, req.Participants)
	if err != nil {
		RecordDBError("update_conversation", "messaging-service")
		slog.ErrorContext(ctx, "Failed to update conversation", logger.Err(err), slog.Int64("conversation_id", conversationIDInt))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update conversation"})
		return
	}

	c.JSON(http.StatusOK, updated)
}

func (h *Handler) deleteConversation(c *gin.Context) {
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

	if _, err = h.svc.GetConversation(ctx, conversationIDInt, userIDInt); err != nil {
		switch {
		case errors.Is(err, domain.ErrNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": "Conversation not found"})
		case errors.Is(err, domain.ErrAccessDenied):
			c.JSON(http.StatusForbidden, gin.H{"error": "Access denied"})
		default:
			slog.ErrorContext(ctx, "Failed to verify conversation access", logger.Err(err), slog.Int64("conversation_id", conversationIDInt))
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete conversation"})
		}
		return
	}

	if err := h.svc.DeleteConversation(ctx, conversationIDInt); err != nil {
		RecordDBError("delete_conversation", "messaging-service")
		slog.ErrorContext(ctx, "Failed to delete conversation", logger.Err(err), slog.Int64("conversation_id", conversationIDInt))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete conversation"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Conversation deleted"})
}

func (h *Handler) removeParticipant(c *gin.Context) {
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

	removeUserID := c.Param("userId")
	removeUserIDInt, err := strconv.ParseInt(removeUserID, 10, 64)
	if err != nil || removeUserIDInt <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid participant ID"})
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
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to remove participant"})
		}
		return
	}

	newParticipants := make([]int64, 0, len(conv.Participants))
	found := false
	for _, p := range conv.Participants {
		if p == removeUserIDInt {
			found = true
		} else {
			newParticipants = append(newParticipants, p)
		}
	}

	if !found {
		c.JSON(http.StatusBadRequest, gin.H{"error": "User is not a participant"})
		return
	}

	if len(newParticipants) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Cannot remove last participant"})
		return
	}

	if _, err = h.svc.UpdateConversation(ctx, conversationIDInt, conv.Title, newParticipants); err != nil {
		RecordDBError("remove_participant", "messaging-service")
		slog.ErrorContext(ctx, "Failed to remove participant", logger.Err(err), slog.Int64("conversation_id", conversationIDInt))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to remove participant"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Participant removed"})
}

func (h *Handler) markConversationRead(c *gin.Context) {
	ctx := c.Request.Context()
	userIDInt, ok := parseUserID(c)
	if !ok {
		return
	}

	conversationIDInt, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || conversationIDInt <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid conversation ID"})
		return
	}

	if err := h.svc.MarkConversationRead(ctx, conversationIDInt, userIDInt); err != nil {
		switch {
		case errors.Is(err, domain.ErrNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": "Conversation not found"})
		case errors.Is(err, domain.ErrAccessDenied):
			c.JSON(http.StatusForbidden, gin.H{"error": "Access denied"})
		default:
			slog.ErrorContext(ctx, "Failed to mark conversation read", logger.Err(err), slog.Int64("conversation_id", conversationIDInt))
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to mark conversation as read"})
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Conversation marked as read"})
}

// Notifications
func (h *Handler) getNotifications(c *gin.Context) {
	ctx := c.Request.Context()
	userIDInt, ok := parseUserID(c)
	if !ok {
		return
	}

	notifications, err := h.svc.GetNotifications(ctx, userIDInt)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to fetch notifications", logger.Err(err), slog.Int64("user_id", userIDInt))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch notifications"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"notifications": notifications})
}

func (h *Handler) markNotificationRead(c *gin.Context) {
	ctx := c.Request.Context()
	userIDInt, ok := parseUserID(c)
	if !ok {
		return
	}

	notificationID := c.Param("id")
	notificationIDInt, err := strconv.ParseInt(notificationID, 10, 64)
	if err != nil || notificationIDInt <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid notification ID"})
		return
	}

	if err := h.svc.MarkNotificationRead(ctx, notificationIDInt, userIDInt); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Notification not found"})
			return
		}
		slog.ErrorContext(ctx, "Failed to mark notification as read", logger.Err(err), slog.Int64("notification_id", notificationIDInt), slog.Int64("user_id", userIDInt))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to mark notification as read"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Notification marked as read"})
}

func (h *Handler) markAllNotificationsRead(c *gin.Context) {
	ctx := c.Request.Context()
	userIDInt, ok := parseUserID(c)
	if !ok {
		return
	}

	if err := h.svc.MarkAllNotificationsRead(ctx, userIDInt); err != nil {
		slog.ErrorContext(ctx, "Failed to mark all notifications as read", logger.Err(err), slog.Int64("user_id", userIDInt))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to mark all notifications as read"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "All notifications marked as read"})
}

// UserStatus
func (h *Handler) getUserStatuses(c *gin.Context) {
	ctx := c.Request.Context()
	statuses, err := h.svc.GetUserStatuses(ctx, nil)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to fetch user statuses", logger.Err(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch user statuses"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"statuses": statuses})
}

func (h *Handler) updateUserStatus(c *gin.Context) {
	ctx := c.Request.Context()
	userIDInt, ok := parseUserID(c)
	if !ok {
		return
	}

	var req struct {
		IsOnline bool `json:"is_online"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request"})
		return
	}

	if err := h.svc.UpdateUserStatus(ctx, userIDInt, req.IsOnline); err != nil {
		slog.ErrorContext(ctx, "Failed to update user status", logger.Err(err), slog.Int64("user_id", userIDInt))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update user status"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Status updated"})
}

// Search
func (h *Handler) searchMessages(c *gin.Context) {
	ctx := c.Request.Context()
	userIDInt, ok := parseUserID(c)
	if !ok {
		return
	}

	query := c.Query("q")
	if query == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Search query required"})
		return
	}

	limitStr := c.DefaultQuery("limit", "50")
	limit, _ := strconv.Atoi(limitStr)
	offsetStr := c.DefaultQuery("offset", "0")
	offset, _ := strconv.Atoi(offsetStr)

	messages, err := h.svc.SearchMessages(ctx, userIDInt, query, limit, offset)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to search messages", logger.Err(err), slog.Int64("user_id", userIDInt))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to search messages"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"messages": messages})
}
