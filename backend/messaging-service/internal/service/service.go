package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"avtoplaneta/pkg/logger"
	"messaging-service/internal/domain"
	"messaging-service/internal/drom"
	"messaging-service/internal/repository"
)

// MessagingService определяет бизнес-логику сервиса сообщений
type MessagingService interface {
	GetConversations(ctx context.Context, userID int64) ([]domain.Conversation, error)
	GetConversation(ctx context.Context, id int64, userID int64) (*domain.Conversation, error)
	CreateConversation(ctx context.Context, title string, participants []int64) (*domain.Conversation, error)
	UpdateConversation(ctx context.Context, id int64, title string, participants []int64) (*domain.Conversation, error)
	DeleteConversation(ctx context.Context, id int64) error

	GetMessages(ctx context.Context, conversationID int64, userID int64) ([]domain.Message, error)
	SendMessage(ctx context.Context, conversationID int64, senderID int64, content string, attachments []string) (*domain.Message, error)
	SendVoiceMessage(ctx context.Context, conversationID int64, senderID int64, voiceURL string) (*domain.Message, error)
	DeleteMessage(ctx context.Context, id int64, userID int64) error
	DeleteMessageInternal(ctx context.Context, id int64) error
	MarkMessageRead(ctx context.Context, messageID int64, userID int64) error
	MarkConversationRead(ctx context.Context, conversationID int64, userID int64) error

	AddReaction(ctx context.Context, messageID int64, userID int64, emoji string) (*domain.Reaction, error)
	RemoveReaction(ctx context.Context, reactionID int64, userID int64) error
	RemoveReactionInternal(ctx context.Context, reactionID int64) error

	GetNotifications(ctx context.Context, userID int64) ([]domain.Notification, error)
	MarkNotificationRead(ctx context.Context, id int64, userID int64) error
	MarkNotificationReadInternal(ctx context.Context, id int64) error
	MarkAllNotificationsRead(ctx context.Context, userID int64) error

	GetUserStatuses(ctx context.Context, userIDs []int64) ([]domain.UserStatus, error)
	UpdateUserStatus(ctx context.Context, userID int64, isOnline bool) error
	GetUserStatus(ctx context.Context, userID int64) (*domain.UserStatus, error)

	SearchMessages(ctx context.Context, userID int64, query string, limit, offset int) ([]domain.Message, error)

	GetDromBriefs(ctx context.Context) ([]domain.DromDialog, error)
	GetDromMessages(ctx context.Context, dialogID string) ([]domain.DromMessage, *domain.DromDialog, error)
	SendDromMessage(ctx context.Context, dialogID string, content string) (*domain.DromMessage, error)
	GetDromAuthStatus(ctx context.Context) (map[string]interface{}, error)
	LoginDrom(ctx context.Context, req drom.LoginRequest) (map[string]interface{}, error)
	SaveDromSession(ctx context.Context, rawSession []byte) error
	LogoutDrom(ctx context.Context) error
}

type messagingService struct {
	repo       repository.MessagingRepository
	redis      *redis.Client
	dromClient drom.Client
}

// NewMessagingService создает экземпляр MessagingService с явными зависимостями.
func NewMessagingService(repo repository.MessagingRepository, redisClient *redis.Client, dromClient drom.Client) MessagingService {
	if dromClient == nil {
		dromClient = drom.NewClient(redisClient, drom.DefaultSessionFile)
	}
	return &messagingService{
		repo:       repo,
		redis:      redisClient,
		dromClient: dromClient,
	}
}

func (s *messagingService) getMessagesFromCache(ctx context.Context, conversationID int64) ([]domain.Message, error) {
	if s.redis == nil {
		return nil, errors.New("redis not initialized")
	}
	key := fmt.Sprintf("messages:%d", conversationID)
	val, err := s.redis.Get(ctx, key).Result()
	if err != nil {
		return nil, err
	}
	var messages []domain.Message
	if err := json.Unmarshal([]byte(val), &messages); err != nil {
		return nil, err
	}
	return messages, nil
}

func (s *messagingService) cacheMessages(ctx context.Context, conversationID int64, messages []domain.Message) {
	if s.redis == nil {
		return
	}
	key := fmt.Sprintf("messages:%d", conversationID)
	data, err := json.Marshal(messages)
	if err != nil {
		return
	}
	if err := s.redis.Set(ctx, key, string(data), 10*time.Minute).Err(); err != nil {
		slog.WarnContext(ctx, "Failed to cache messages in Redis", logger.Err(err), slog.Int64("conversation_id", conversationID))
	}
}

func (s *messagingService) invalidateMessagesCache(ctx context.Context, conversationID int64) {
	if s.redis == nil {
		return
	}
	key := fmt.Sprintf("messages:%d", conversationID)
	if err := s.redis.Del(ctx, key).Err(); err != nil {
		slog.WarnContext(ctx, "Failed to invalidate messages cache in Redis", logger.Err(err), slog.Int64("conversation_id", conversationID))
	}
}

func (s *messagingService) GetConversations(ctx context.Context, userID int64) ([]domain.Conversation, error) {
	return s.repo.GetConversations(ctx, userID)
}

func (s *messagingService) GetConversation(ctx context.Context, id int64, userID int64) (*domain.Conversation, error) {
	conv, err := s.repo.GetConversation(ctx, id)
	if err != nil {
		return nil, err
	}

	if userID > 0 && !conv.HasParticipant(userID) {
		return nil, domain.ErrAccessDenied
	}

	return conv, nil
}

func (s *messagingService) CreateConversation(ctx context.Context, title string, participants []int64) (*domain.Conversation, error) {
	conv := domain.Conversation{
		Participants:  participants,
		Title:         title,
		CreatedAt:     time.Now(),
		LastMessageAt: time.Now(),
	}
	if err := s.repo.CreateConversation(ctx, &conv); err != nil {
		return nil, err
	}
	return &conv, nil
}

func (s *messagingService) UpdateConversation(ctx context.Context, id int64, title string, participants []int64) (*domain.Conversation, error) {
	return s.repo.UpdateConversation(ctx, id, title, participants)
}

func (s *messagingService) DeleteConversation(ctx context.Context, id int64) error {
	s.invalidateMessagesCache(ctx, id)
	return s.repo.DeleteConversation(ctx, id)
}

func (s *messagingService) GetMessages(ctx context.Context, conversationID int64, userID int64) ([]domain.Message, error) {
	if userID > 0 {
		conv, err := s.repo.GetConversation(ctx, conversationID)
		if err != nil {
			return nil, err
		}
		if !conv.HasParticipant(userID) {
			return nil, domain.ErrAccessDenied
		}
	}

	cached, err := s.getMessagesFromCache(ctx, conversationID)
	if err == nil && len(cached) > 0 {
		return cached, nil
	}

	messages, err := s.repo.GetMessages(ctx, conversationID)
	if err != nil {
		return nil, err
	}

	s.cacheMessages(ctx, conversationID, messages)
	return messages, nil
}

func (s *messagingService) SendMessage(ctx context.Context, conversationID int64, senderID int64, content string, attachments []string) (*domain.Message, error) {
	if senderID <= 0 {
		return nil, domain.ErrAccessDenied
	}

	msg := domain.Message{
		ConversationID: conversationID,
		SenderID:       senderID,
		Content:        content,
		MessageType:    "text",
		CreatedAt:      time.Now(),
		ReadBy:         []int64{senderID},
		Attachments:    attachments,
	}

	if err := s.repo.RunInTx(ctx, func(txCtx context.Context) error {
		conv, err := s.repo.GetConversation(txCtx, conversationID)
		if err != nil {
			return err
		}
		if !conv.HasParticipant(senderID) {
			return domain.ErrAccessDenied
		}
		if err := s.repo.CreateMessage(txCtx, &msg); err != nil {
			return err
		}
		return s.repo.UpdateConversationLastMessage(txCtx, conversationID, msg.CreatedAt, msg.Content)
	}); err != nil {
		return nil, err
	}

	s.invalidateMessagesCache(ctx, conversationID)
	return &msg, nil
}

func (s *messagingService) SendVoiceMessage(ctx context.Context, conversationID int64, senderID int64, voiceURL string) (*domain.Message, error) {
	if senderID <= 0 {
		return nil, domain.ErrAccessDenied
	}

	msg := domain.Message{
		ConversationID: conversationID,
		SenderID:       senderID,
		Content:        "[Голосовое сообщение]",
		MessageType:    "voice",
		VoiceURL:       voiceURL,
		CreatedAt:      time.Now(),
		ReadBy:         []int64{senderID},
		Attachments:    []string{},
	}

	if err := s.repo.RunInTx(ctx, func(txCtx context.Context) error {
		conv, err := s.repo.GetConversation(txCtx, conversationID)
		if err != nil {
			return err
		}
		if !conv.HasParticipant(senderID) {
			return domain.ErrAccessDenied
		}
		if err := s.repo.CreateMessage(txCtx, &msg); err != nil {
			return err
		}
		return s.repo.UpdateConversationLastMessage(txCtx, conversationID, msg.CreatedAt, msg.Content)
	}); err != nil {
		return nil, err
	}

	s.invalidateMessagesCache(ctx, conversationID)
	return &msg, nil
}

func (s *messagingService) DeleteMessage(ctx context.Context, id int64, userID int64) error {
	if userID <= 0 {
		return domain.ErrAccessDenied
	}
	msg, err := s.repo.GetMessageByID(ctx, id)
	if err != nil {
		return err
	}
	if msg == nil {
		return domain.ErrNotFound
	}
	if msg.SenderID != userID {
		return domain.ErrAccessDenied
	}

	if err := s.repo.DeleteMessage(ctx, id); err != nil {
		return err
	}

	s.invalidateMessagesCache(ctx, msg.ConversationID)
	return nil
}

func (s *messagingService) DeleteMessageInternal(ctx context.Context, id int64) error {
	msg, err := s.repo.GetMessageByID(ctx, id)
	if err != nil {
		return err
	}
	if msg == nil {
		return domain.ErrNotFound
	}
	if err := s.repo.DeleteMessage(ctx, id); err != nil {
		return err
	}
	s.invalidateMessagesCache(ctx, msg.ConversationID)
	return nil
}

func (s *messagingService) MarkMessageRead(ctx context.Context, messageID int64, userID int64) error {
	if userID <= 0 {
		return domain.ErrAccessDenied
	}
	msg, err := s.repo.GetMessageByID(ctx, messageID)
	if err != nil {
		return err
	}
	if msg == nil {
		return domain.ErrNotFound
	}

	conv, err := s.repo.GetConversation(ctx, msg.ConversationID)
	if err != nil {
		return err
	}
	if !conv.HasParticipant(userID) {
		return domain.ErrAccessDenied
	}

	if err := s.repo.AddUserToReadBy(ctx, messageID, userID); err != nil {
		return err
	}

	s.invalidateMessagesCache(ctx, msg.ConversationID)
	return nil
}

func (s *messagingService) MarkConversationRead(ctx context.Context, conversationID int64, userID int64) error {
	if userID <= 0 {
		return domain.ErrAccessDenied
	}
	conv, err := s.repo.GetConversation(ctx, conversationID)
	if err != nil {
		return err
	}
	if !conv.HasParticipant(userID) {
		return domain.ErrAccessDenied
	}

	if err := s.repo.MarkConversationRead(ctx, conversationID, userID); err != nil {
		return err
	}

	s.invalidateMessagesCache(ctx, conversationID)
	return nil
}

func (s *messagingService) AddReaction(ctx context.Context, messageID int64, userID int64, emoji string) (*domain.Reaction, error) {
	if userID <= 0 {
		return nil, domain.ErrAccessDenied
	}
	cleanEmoji := strings.TrimSpace(emoji)
	if cleanEmoji == "" {
		return nil, domain.ErrInvalidInput
	}

	msg, err := s.repo.GetMessageByID(ctx, messageID)
	if err != nil {
		return nil, err
	}
	if msg == nil {
		return nil, domain.ErrNotFound
	}

	conv, err := s.repo.GetConversation(ctx, msg.ConversationID)
	if err != nil {
		return nil, err
	}
	if !conv.HasParticipant(userID) {
		return nil, domain.ErrAccessDenied
	}

	reaction := domain.Reaction{
		MessageID: messageID,
		UserID:    userID,
		Emoji:     cleanEmoji,
	}

	if err := s.repo.CreateReaction(ctx, &reaction); err != nil {
		return nil, err
	}

	s.invalidateMessagesCache(ctx, msg.ConversationID)
	return &reaction, nil
}

func (s *messagingService) RemoveReaction(ctx context.Context, reactionID int64, userID int64) error {
	if userID <= 0 {
		return domain.ErrAccessDenied
	}
	reaction, err := s.repo.GetReactionByID(ctx, reactionID)
	if err != nil {
		return err
	}
	if reaction.UserID != userID {
		return domain.ErrAccessDenied
	}

	msg, err := s.repo.GetMessageByID(ctx, reaction.MessageID)
	if err != nil {
		return err
	}
	if msg == nil {
		return domain.ErrNotFound
	}

	if err := s.repo.DeleteReaction(ctx, reactionID); err != nil {
		return err
	}

	s.invalidateMessagesCache(ctx, msg.ConversationID)
	return nil
}

func (s *messagingService) RemoveReactionInternal(ctx context.Context, reactionID int64) error {
	reaction, err := s.repo.GetReactionByID(ctx, reactionID)
	if err != nil {
		return err
	}

	msg, err := s.repo.GetMessageByID(ctx, reaction.MessageID)
	if err != nil {
		return err
	}
	if msg == nil {
		return domain.ErrNotFound
	}

	if err := s.repo.DeleteReaction(ctx, reactionID); err != nil {
		return err
	}

	s.invalidateMessagesCache(ctx, msg.ConversationID)
	return nil
}

func (s *messagingService) GetNotifications(ctx context.Context, userID int64) ([]domain.Notification, error) {
	return s.repo.GetNotifications(ctx, userID)
}

func (s *messagingService) MarkNotificationRead(ctx context.Context, id int64, userID int64) error {
	if userID <= 0 {
		return domain.ErrAccessDenied
	}
	return s.repo.MarkNotificationRead(ctx, id, userID)
}

func (s *messagingService) MarkNotificationReadInternal(ctx context.Context, id int64) error {
	return s.repo.MarkNotificationReadByID(ctx, id)
}

func (s *messagingService) MarkAllNotificationsRead(ctx context.Context, userID int64) error {
	return s.repo.MarkAllNotificationsRead(ctx, userID)
}

func (s *messagingService) GetUserStatuses(ctx context.Context, userIDs []int64) ([]domain.UserStatus, error) {
	return s.repo.GetUserStatuses(ctx, userIDs)
}

func (s *messagingService) UpdateUserStatus(ctx context.Context, userID int64, isOnline bool) error {
	status := domain.UserStatus{
		UserID:   userID,
		IsOnline: isOnline,
		LastSeen: time.Now(),
	}
	return s.repo.UpsertUserStatus(ctx, &status)
}

func (s *messagingService) GetUserStatus(ctx context.Context, userID int64) (*domain.UserStatus, error) {
	return s.repo.GetUserStatusByUserID(ctx, userID)
}

func (s *messagingService) SearchMessages(ctx context.Context, userID int64, query string, limit, offset int) ([]domain.Message, error) {
	if userID <= 0 {
		return nil, domain.ErrAccessDenied
	}
	return s.repo.SearchMessages(ctx, userID, query, limit, offset)
}

func (s *messagingService) GetDromBriefs(ctx context.Context) ([]domain.DromDialog, error) {
	return s.dromClient.GetBriefs(ctx)
}

func (s *messagingService) GetDromMessages(ctx context.Context, dialogID string) ([]domain.DromMessage, *domain.DromDialog, error) {
	return s.dromClient.GetMessages(ctx, dialogID)
}

func (s *messagingService) SendDromMessage(ctx context.Context, dialogID string, content string) (*domain.DromMessage, error) {
	return s.dromClient.SendMessage(ctx, dialogID, content)
}

func (s *messagingService) GetDromAuthStatus(ctx context.Context) (map[string]interface{}, error) {
	return s.dromClient.GetAuthStatus(ctx)
}

func (s *messagingService) LoginDrom(ctx context.Context, req drom.LoginRequest) (map[string]interface{}, error) {
	return s.dromClient.Login(ctx, req)
}

func (s *messagingService) SaveDromSession(ctx context.Context, rawSession []byte) error {
	return s.dromClient.SaveSession(ctx, rawSession)
}

func (s *messagingService) LogoutDrom(ctx context.Context) error {
	return s.dromClient.Logout(ctx)
}
