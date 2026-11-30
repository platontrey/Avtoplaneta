package grpc

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	msgv1 "avtoplaneta/gen/messaging/v1"
	"avtoplaneta/pkg/grpcserver"
	"messaging-service/internal/domain"
	"messaging-service/internal/service"
)

// MessagingGRPCServer реализует gRPC-сервер для MessagingService
type MessagingGRPCServer struct {
	msgv1.UnimplementedMessagingServiceServer
	svc service.MessagingService
}

// NewMessagingGRPCServer создаёт новый gRPC-сервер с явной инъекцией сервиса
func NewMessagingGRPCServer(svc service.MessagingService) *MessagingGRPCServer {
	return &MessagingGRPCServer{svc: svc}
}

// StartGRPCServer запускает gRPC-сервер на указанном порту с поддержкой graceful shutdown
func StartGRPCServer(ctx context.Context, svc service.MessagingService, port string) error {
	srv := grpcserver.New("messaging.v1.MessagingService", port)
	msgv1.RegisterMessagingServiceServer(srv.RawServer(), NewMessagingGRPCServer(svc))
	return srv.Run(ctx)
}

// ─── Conversations ──────────────────────────────────────────────────────────

func (s *MessagingGRPCServer) GetConversations(ctx context.Context, req *msgv1.GetConversationsRequest) (*msgv1.GetConversationsResponse, error) {
	conversations, err := s.svc.GetConversations(ctx, req.GetUserId())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "не удалось получить диалоги: %v", err)
	}

	protoConvs := make([]*msgv1.Conversation, len(conversations))
	for i := range conversations {
		protoConvs[i] = conversations[i].ToProto()
	}

	return &msgv1.GetConversationsResponse{Conversations: protoConvs}, nil
}

func (s *MessagingGRPCServer) CreateConversation(ctx context.Context, req *msgv1.CreateConversationRequest) (*msgv1.CreateConversationResponse, error) {
	conv, err := s.svc.CreateConversation(ctx, req.GetTitle(), req.GetParticipants())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "не удалось создать диалог: %v", err)
	}

	return &msgv1.CreateConversationResponse{Conversation: conv.ToProto()}, nil
}

func (s *MessagingGRPCServer) GetConversation(ctx context.Context, req *msgv1.GetConversationRequest) (*msgv1.GetConversationResponse, error) {
	conv, err := s.svc.GetConversation(ctx, req.GetId(), 0)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "диалог не найден")
		}
		return nil, status.Errorf(codes.Internal, "не удалось получить диалог: %v", err)
	}
	return &msgv1.GetConversationResponse{Conversation: conv.ToProto()}, nil
}

func (s *MessagingGRPCServer) UpdateConversation(ctx context.Context, req *msgv1.UpdateConversationRequest) (*msgv1.UpdateConversationResponse, error) {
	conv, err := s.svc.GetConversation(ctx, req.GetId(), 0)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "диалог не найден")
		}
		return nil, status.Errorf(codes.Internal, "не удалось получить диалог: %v", err)
	}

	title := conv.Title
	if req.GetTitle() != "" {
		title = req.GetTitle()
	}

	updated, err := s.svc.UpdateConversation(ctx, req.GetId(), title, conv.Participants)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "не удалось обновить диалог: %v", err)
	}

	return &msgv1.UpdateConversationResponse{Conversation: updated.ToProto()}, nil
}

func (s *MessagingGRPCServer) DeleteConversation(ctx context.Context, req *msgv1.DeleteConversationRequest) (*msgv1.DeleteConversationResponse, error) {
	if err := s.svc.DeleteConversation(ctx, req.GetId()); err != nil {
		return nil, status.Errorf(codes.Internal, "не удалось удалить диалог: %v", err)
	}
	return &msgv1.DeleteConversationResponse{}, nil
}

func (s *MessagingGRPCServer) RemoveParticipant(ctx context.Context, req *msgv1.RemoveParticipantRequest) (*msgv1.RemoveParticipantResponse, error) {
	conv, err := s.svc.GetConversation(ctx, req.GetConversationId(), req.GetRequesterId())
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "диалог не найден")
		}
		if errors.Is(err, domain.ErrAccessDenied) {
			return nil, status.Error(codes.PermissionDenied, "нет доступа к диалогу")
		}
		return nil, status.Errorf(codes.Internal, "не удалось получить диалог: %v", err)
	}

	newParticipants := make([]int64, 0, len(conv.Participants))
	for _, p := range conv.Participants {
		if p != req.GetUserId() {
			newParticipants = append(newParticipants, p)
		}
	}

	if _, err = s.svc.UpdateConversation(ctx, req.GetConversationId(), conv.Title, newParticipants); err != nil {
		return nil, status.Errorf(codes.Internal, "не удалось удалить участника: %v", err)
	}

	return &msgv1.RemoveParticipantResponse{}, nil
}

// ─── Messages ───────────────────────────────────────────────────────────────

func (s *MessagingGRPCServer) GetMessages(ctx context.Context, req *msgv1.GetMessagesRequest) (*msgv1.GetMessagesResponse, error) {
	messages, err := s.svc.GetMessages(ctx, req.GetConversationId(), 0)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "не удалось получить сообщения: %v", err)
	}

	protoMsgs := make([]*msgv1.Message, len(messages))
	for i := range messages {
		protoMsgs[i] = messages[i].ToProto()
	}

	return &msgv1.GetMessagesResponse{Messages: protoMsgs}, nil
}

func (s *MessagingGRPCServer) SendMessage(ctx context.Context, req *msgv1.SendMessageRequest) (*msgv1.SendMessageResponse, error) {
	msg, err := s.svc.SendMessage(ctx, req.GetConversationId(), req.GetSenderId(), req.GetContent(), nil)
	if err != nil {
		if errors.Is(err, domain.ErrAccessDenied) {
			return nil, status.Error(codes.PermissionDenied, "нет доступа к диалогу")
		}
		if errors.Is(err, domain.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "диалог не найден")
		}
		return nil, status.Errorf(codes.Internal, "не удалось отправить сообщение: %v", err)
	}

	return &msgv1.SendMessageResponse{Message: msg.ToProto()}, nil
}

func (s *MessagingGRPCServer) SendVoiceMessage(stream msgv1.MessagingService_SendVoiceMessageServer) error {
	var conversationID int64
	var senderID int64
	var fileData []byte

	for {
		chunk, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			return status.Errorf(codes.Internal, "ошибка чтения stream: %v", err)
		}
		conversationID = chunk.GetConversationId()
		senderID = chunk.GetSenderId()
		fileData = append(fileData, chunk.GetData()...)
	}

	if conversationID == 0 || senderID == 0 {
		return status.Error(codes.InvalidArgument, "conversation_id и sender_id обязательны")
	}

	if err := os.MkdirAll("./uploads/voice", 0755); err != nil {
		return status.Errorf(codes.Internal, "не удалось создать директорию для голосовых: %v", err)
	}
	filename := fmt.Sprintf("voice_%d_%d.ogg", conversationID, time.Now().UnixNano())
	filePath := filepath.Join("./uploads/voice", filename)
	if err := os.WriteFile(filePath, fileData, 0644); err != nil {
		return status.Errorf(codes.Internal, "не удалось сохранить голосовое сообщение: %v", err)
	}

	voiceURL := "/api/v1/messaging/uploads/voice/" + filename

	msg, err := s.svc.SendVoiceMessage(stream.Context(), conversationID, senderID, voiceURL)
	if err != nil {
		_ = os.Remove(filePath)
		if errors.Is(err, domain.ErrAccessDenied) {
			return status.Error(codes.PermissionDenied, "нет доступа к диалогу")
		}
		if errors.Is(err, domain.ErrNotFound) {
			return status.Error(codes.NotFound, "диалог не найден")
		}
		return status.Errorf(codes.Internal, "не удалось отправить голосовое сообщение: %v", err)
	}

	return stream.SendAndClose(&msgv1.SendVoiceMessageResponse{Message: msg.ToProto()})
}

func (s *MessagingGRPCServer) DeleteMessage(ctx context.Context, req *msgv1.DeleteMessageRequest) (*msgv1.DeleteMessageResponse, error) {
	if err := s.svc.DeleteMessageInternal(ctx, req.GetId()); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "сообщение не найдено")
		}
		return nil, status.Errorf(codes.Internal, "не удалось удалить сообщение: %v", err)
	}
	return &msgv1.DeleteMessageResponse{}, nil
}

func (s *MessagingGRPCServer) MarkMessageRead(ctx context.Context, req *msgv1.MarkMessageReadRequest) (*msgv1.MarkMessageReadResponse, error) {
	if err := s.svc.MarkMessageRead(ctx, req.GetMessageId(), req.GetUserId()); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "сообщение не найдено")
		}
		if errors.Is(err, domain.ErrAccessDenied) {
			return nil, status.Error(codes.PermissionDenied, "нет доступа к диалогу")
		}
		return nil, status.Errorf(codes.Internal, "не удалось отметить сообщение прочитанным: %v", err)
	}
	return &msgv1.MarkMessageReadResponse{}, nil
}

// ─── Reactions ──────────────────────────────────────────────────────────────

func (s *MessagingGRPCServer) AddReaction(ctx context.Context, req *msgv1.AddReactionRequest) (*msgv1.AddReactionResponse, error) {
	reaction, err := s.svc.AddReaction(ctx, req.GetMessageId(), req.GetUserId(), req.GetEmoji())
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "сообщение не найдено")
		}
		if errors.Is(err, domain.ErrAccessDenied) {
			return nil, status.Error(codes.PermissionDenied, "нет доступа к диалогу")
		}
		if errors.Is(err, domain.ErrInvalidInput) {
			return nil, status.Error(codes.InvalidArgument, "некорректная реакция")
		}
		return nil, status.Errorf(codes.Internal, "не удалось добавить реакцию: %v", err)
	}

	return &msgv1.AddReactionResponse{Reaction: reaction.ToProto()}, nil
}

func (s *MessagingGRPCServer) RemoveReaction(ctx context.Context, req *msgv1.RemoveReactionRequest) (*msgv1.RemoveReactionResponse, error) {
	if err := s.svc.RemoveReactionInternal(ctx, req.GetReactionId()); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "реакция не найдена")
		}
		return nil, status.Errorf(codes.Internal, "не удалось удалить реакцию: %v", err)
	}
	return &msgv1.RemoveReactionResponse{}, nil
}

// ─── Notifications ──────────────────────────────────────────────────────────

func (s *MessagingGRPCServer) GetNotifications(ctx context.Context, req *msgv1.GetNotificationsRequest) (*msgv1.GetNotificationsResponse, error) {
	notifications, err := s.svc.GetNotifications(ctx, req.GetUserId())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "не удалось получить уведомления: %v", err)
	}

	protoNotifs := make([]*msgv1.Notification, len(notifications))
	for i := range notifications {
		protoNotifs[i] = notifications[i].ToProto()
	}

	return &msgv1.GetNotificationsResponse{Notifications: protoNotifs}, nil
}

func (s *MessagingGRPCServer) MarkNotificationRead(ctx context.Context, req *msgv1.MarkNotificationReadRequest) (*msgv1.MarkNotificationReadResponse, error) {
	if err := s.svc.MarkNotificationReadInternal(ctx, req.GetId()); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "уведомление не найдено")
		}
		return nil, status.Errorf(codes.Internal, "не удалось отметить уведомление: %v", err)
	}
	return &msgv1.MarkNotificationReadResponse{}, nil
}

func (s *MessagingGRPCServer) MarkAllNotificationsRead(ctx context.Context, req *msgv1.MarkAllNotificationsReadRequest) (*msgv1.MarkAllNotificationsReadResponse, error) {
	if err := s.svc.MarkAllNotificationsRead(ctx, req.GetUserId()); err != nil {
		return nil, status.Errorf(codes.Internal, "не удалось отметить все уведомления: %v", err)
	}
	return &msgv1.MarkAllNotificationsReadResponse{}, nil
}

// ─── User Status ────────────────────────────────────────────────────────────

func (s *MessagingGRPCServer) GetUserStatuses(ctx context.Context, req *msgv1.GetUserStatusesRequest) (*msgv1.GetUserStatusesResponse, error) {
	statuses, err := s.svc.GetUserStatuses(ctx, req.GetUserIds())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "не удалось получить статусы: %v", err)
	}

	protoStatuses := make([]*msgv1.UserStatus, len(statuses))
	for i := range statuses {
		protoStatuses[i] = statuses[i].ToProto()
	}

	return &msgv1.GetUserStatusesResponse{Statuses: protoStatuses}, nil
}

func (s *MessagingGRPCServer) UpdateUserStatus(ctx context.Context, req *msgv1.UpdateUserStatusRequest) (*msgv1.UpdateUserStatusResponse, error) {
	if err := s.svc.UpdateUserStatus(ctx, req.GetUserId(), req.GetIsOnline()); err != nil {
		return nil, status.Errorf(codes.Internal, "не удалось обновить статус: %v", err)
	}

	us, err := s.svc.GetUserStatus(ctx, req.GetUserId())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "не удалось получить статус: %v", err)
	}

	return &msgv1.UpdateUserStatusResponse{Status: us.ToProto()}, nil
}

// ─── Search ─────────────────────────────────────────────────────────────────

func (s *MessagingGRPCServer) SearchMessages(ctx context.Context, req *msgv1.SearchMessagesRequest) (*msgv1.SearchMessagesResponse, error) {
	if req.GetUserId() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "user_id обязателен для поиска")
	}

	limit := int(req.GetLimit())
	if limit == 0 {
		limit = 50
	}

	messages, err := s.svc.SearchMessages(ctx, req.GetUserId(), req.GetQuery(), limit, int(req.GetOffset()))
	if err != nil {
		if errors.Is(err, domain.ErrAccessDenied) {
			return nil, status.Error(codes.PermissionDenied, "нет доступа")
		}
		return nil, status.Errorf(codes.Internal, "не удалось выполнить поиск: %v", err)
	}

	protoMsgs := make([]*msgv1.Message, len(messages))
	for i := range messages {
		protoMsgs[i] = messages[i].ToProto()
	}

	return &msgv1.SearchMessagesResponse{Messages: protoMsgs}, nil
}

// ─── Drom Integration ───────────────────────────────────────────────────────

func (s *MessagingGRPCServer) GetDromDialogs(ctx context.Context, _ *msgv1.GetDromDialogsRequest) (*msgv1.GetDromDialogsResponse, error) {
	dialogs, err := s.svc.GetDromBriefs(ctx)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "не удалось получить диалоги Drom: %v", err)
	}

	protoDialogs := make([]*msgv1.DromDialog, len(dialogs))
	for i := range dialogs {
		protoDialogs[i] = dialogs[i].ToProto()
	}

	return &msgv1.GetDromDialogsResponse{Dialogs: protoDialogs}, nil
}

func (s *MessagingGRPCServer) GetDromMessages(ctx context.Context, req *msgv1.GetDromMessagesRequest) (*msgv1.GetDromMessagesResponse, error) {
	messages, dialogMeta, err := s.svc.GetDromMessages(ctx, req.GetDialogId())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "не удалось получить сообщения Drom: %v", err)
	}

	protoMsgs := make([]*msgv1.DromMessage, len(messages))
	for i := range messages {
		protoMsgs[i] = messages[i].ToProto()
	}

	return &msgv1.GetDromMessagesResponse{
		Messages: protoMsgs,
		Dialog:   dialogMeta.ToProto(),
	}, nil
}

func (s *MessagingGRPCServer) SendDromMessage(ctx context.Context, req *msgv1.SendDromMessageRequest) (*msgv1.SendDromMessageResponse, error) {
	if _, err := s.svc.SendDromMessage(ctx, req.GetDialogId(), req.GetContent()); err != nil {
		return nil, status.Errorf(codes.Internal, "не удалось отправить сообщение в Drom: %v", err)
	}

	return &msgv1.SendDromMessageResponse{Success: true}, nil
}
