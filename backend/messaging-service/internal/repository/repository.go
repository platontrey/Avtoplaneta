package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"avtoplaneta/pkg/postgres"
	"messaging-service/db/sqlc"
	"messaging-service/internal/domain"
)

// MessagingRepository определяет контракт доступа к хранилищу messaging-service
type MessagingRepository interface {
	RunInTx(ctx context.Context, fn func(context.Context) error) error

	GetConversations(ctx context.Context, userID int64) ([]domain.Conversation, error)
	GetConversation(ctx context.Context, id int64) (*domain.Conversation, error)
	CreateConversation(ctx context.Context, conv *domain.Conversation) error
	UpdateConversation(ctx context.Context, id int64, title string, participants []int64) (*domain.Conversation, error)
	UpdateConversationLastMessage(ctx context.Context, id int64, lastMessageAt time.Time, lastMessage string) error
	DeleteConversation(ctx context.Context, id int64) error

	GetMessages(ctx context.Context, conversationID int64) ([]domain.Message, error)
	GetMessageByID(ctx context.Context, id int64) (*domain.Message, error)
	CreateMessage(ctx context.Context, msg *domain.Message) error
	DeleteMessage(ctx context.Context, id int64) error
	DeleteMessagesByConversationID(ctx context.Context, conversationID int64) error
	AddUserToReadBy(ctx context.Context, messageID int64, userID int64) error
	MarkConversationRead(ctx context.Context, conversationID int64, userID int64) error

	GetReactionByID(ctx context.Context, id int64) (*domain.Reaction, error)
	CreateReaction(ctx context.Context, reaction *domain.Reaction) error
	DeleteReaction(ctx context.Context, id int64) error
	DeleteReactionByFields(ctx context.Context, messageID int64, userID int64, emoji string) error

	CreateMention(ctx context.Context, mention *domain.Mention) error

	GetNotifications(ctx context.Context, userID int64) ([]domain.Notification, error)
	CreateNotification(ctx context.Context, notification *domain.Notification) error
	MarkNotificationRead(ctx context.Context, id int64, userID int64) error
	MarkNotificationReadByID(ctx context.Context, id int64) error
	MarkAllNotificationsRead(ctx context.Context, userID int64) error

	GetUserStatuses(ctx context.Context, userIDs []int64) ([]domain.UserStatus, error)
	GetUserStatusByUserID(ctx context.Context, userID int64) (*domain.UserStatus, error)
	UpsertUserStatus(ctx context.Context, status *domain.UserStatus) error

	SearchMessages(ctx context.Context, userID int64, query string, limit, offset int) ([]domain.Message, error)
}

type messagingRepository struct {
	pool    *pgxpool.Pool
	queries *sqlc.Queries
}

// NewMessagingRepository создает экземпляр репозитория на базе *pgxpool.Pool и sqlc
func NewMessagingRepository(pool *pgxpool.Pool) MessagingRepository {
	return &messagingRepository{
		pool:    pool,
		queries: sqlc.New(pool),
	}
}

func (r *messagingRepository) q(ctx context.Context) *sqlc.Queries {
	if tx, ok := postgres.TxFromContext(ctx); ok {
		return r.queries.WithTx(tx)
	}
	return r.queries
}

func (r *messagingRepository) RunInTx(ctx context.Context, fn func(context.Context) error) error {
	return postgres.RunInTransaction(ctx, r.pool, fn)
}

func toTime(t pgtype.Timestamptz) time.Time {
	if !t.Valid {
		return time.Time{}
	}
	return t.Time
}

func toTimestamptz(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t, Valid: !t.IsZero()}
}

func sqlcConversationToDomain(c sqlc.Conversation) domain.Conversation {
	return domain.Conversation{
		ID:            c.ID,
		Participants:  c.Participants,
		Title:         c.Title,
		CreatedAt:     toTime(c.CreatedAt),
		LastMessageAt: toTime(c.LastMessageAt),
		LastMessage:   c.LastMessage,
	}
}

func (r *messagingRepository) GetConversations(ctx context.Context, userID int64) ([]domain.Conversation, error) {
	rows, err := r.q(ctx).GetConversations(ctx, userID)
	if err != nil {
		return nil, err
	}

	result := make([]domain.Conversation, len(rows))
	for i, row := range rows {
		result[i] = domain.Conversation{
			ID:            row.ID,
			Participants:  row.Participants,
			Title:         row.Title,
			CreatedAt:     toTime(row.CreatedAt),
			LastMessageAt: toTime(row.LastMessageAt),
			LastMessage:   row.LastMessage,
			UnreadCount:   row.UnreadCount,
		}
	}
	return result, nil
}

func (r *messagingRepository) GetConversation(ctx context.Context, id int64) (*domain.Conversation, error) {
	c, err := r.q(ctx).GetConversation(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%w: %w", domain.ErrNotFound, err)
		}
		return nil, err
	}
	conv := sqlcConversationToDomain(c)
	return &conv, nil
}

func (r *messagingRepository) CreateConversation(ctx context.Context, conv *domain.Conversation) error {
	params := sqlc.CreateConversationParams{
		Participants:  conv.Participants,
		Title:         conv.Title,
		CreatedAt:     toTimestamptz(conv.CreatedAt),
		LastMessageAt: toTimestamptz(conv.LastMessageAt),
		LastMessage:   conv.LastMessage,
	}

	c, err := r.q(ctx).CreateConversation(ctx, params)
	if err != nil {
		return err
	}
	conv.ID = c.ID
	return nil
}

func (r *messagingRepository) UpdateConversation(ctx context.Context, id int64, title string, participants []int64) (*domain.Conversation, error) {
	params := sqlc.UpdateConversationParams{
		ID:           id,
		Title:        title,
		Participants: participants,
	}

	c, err := r.q(ctx).UpdateConversation(ctx, params)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%w: %w", domain.ErrNotFound, err)
		}
		return nil, err
	}
	conv := sqlcConversationToDomain(c)
	return &conv, nil
}

func (r *messagingRepository) UpdateConversationLastMessage(ctx context.Context, id int64, lastMessageAt time.Time, lastMessage string) error {
	return r.q(ctx).UpdateConversationLastMessage(ctx, sqlc.UpdateConversationLastMessageParams{
		ID:            id,
		LastMessageAt: toTimestamptz(lastMessageAt),
		LastMessage:   lastMessage,
	})
}

func (r *messagingRepository) DeleteConversation(ctx context.Context, id int64) error {
	return postgres.RunInTransaction(ctx, r.pool, func(txCtx context.Context) error {
		qtx := r.q(txCtx)
		if err := qtx.DeleteMessagesByConversationID(txCtx, id); err != nil {
			return err
		}
		return qtx.DeleteConversation(txCtx, id)
	})
}

func sqlcMessageToDomain(m sqlc.Message) domain.Message {
	return domain.Message{
		ID:             m.ID,
		ConversationID: m.ConversationID,
		SenderID:       m.SenderID,
		Content:        m.Content,
		MessageType:    m.MessageType,
		VoiceURL:       m.VoiceUrl,
		CreatedAt:      toTime(m.CreatedAt),
		ReadBy:         m.ReadBy,
		Attachments:    m.Attachments,
	}
}

func (r *messagingRepository) populateMessagesRelations(ctx context.Context, dbMsgs []sqlc.Message) ([]domain.Message, error) {
	if len(dbMsgs) == 0 {
		return []domain.Message{}, nil
	}

	msgIDs := make([]int64, len(dbMsgs))
	for i, m := range dbMsgs {
		msgIDs[i] = m.ID
	}

	q := r.q(ctx)
	reactions, err := q.GetReactionsByMessageIDs(ctx, msgIDs)
	if err != nil {
		return nil, err
	}

	mentions, err := q.GetMentionsByMessageIDs(ctx, msgIDs)
	if err != nil {
		return nil, err
	}

	reactionsMap := make(map[int64][]domain.Reaction)
	for _, re := range reactions {
		reactionsMap[re.MessageID] = append(reactionsMap[re.MessageID], domain.Reaction{
			ID:        re.ID,
			MessageID: re.MessageID,
			UserID:    re.UserID,
			Emoji:     re.Emoji,
		})
	}

	mentionsMap := make(map[int64][]domain.Mention)
	for _, me := range mentions {
		mentionsMap[me.MessageID] = append(mentionsMap[me.MessageID], domain.Mention{
			ID:         me.ID,
			MessageID:  me.MessageID,
			Type:       me.Type,
			ResourceID: me.ResourceID,
			Text:       me.Text,
		})
	}

	result := make([]domain.Message, len(dbMsgs))
	for i, m := range dbMsgs {
		msg := sqlcMessageToDomain(m)
		msg.Reactions = reactionsMap[m.ID]
		msg.Mentions = mentionsMap[m.ID]
		if msg.Reactions == nil {
			msg.Reactions = []domain.Reaction{}
		}
		if msg.Mentions == nil {
			msg.Mentions = []domain.Mention{}
		}
		result[i] = msg
	}

	return result, nil
}

func (r *messagingRepository) GetMessages(ctx context.Context, conversationID int64) ([]domain.Message, error) {
	rows, err := r.q(ctx).GetMessagesByConversationID(ctx, conversationID)
	if err != nil {
		return nil, err
	}
	dbMsgs := make([]sqlc.Message, len(rows))
	for i, row := range rows {
		dbMsgs[i] = sqlc.Message{
			ID:             row.ID,
			ConversationID: row.ConversationID,
			SenderID:       row.SenderID,
			CreatedAt:      row.CreatedAt,
			MessageType:    row.MessageType,
			VoiceUrl:       row.VoiceUrl,
			Content:        row.Content,
			ReadBy:         row.ReadBy,
			Attachments:    row.Attachments,
			SearchVector:   row.SearchVector,
		}
	}
	return r.populateMessagesRelations(ctx, dbMsgs)
}

func (r *messagingRepository) GetMessageByID(ctx context.Context, id int64) (*domain.Message, error) {
	row, err := r.q(ctx).GetMessageByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%w: %w", domain.ErrNotFound, err)
		}
		return nil, err
	}
	msgs, err := r.populateMessagesRelations(ctx, []sqlc.Message{row})
	if err != nil {
		return nil, err
	}
	if len(msgs) == 0 {
		return nil, domain.ErrNotFound
	}
	return &msgs[0], nil
}

func (r *messagingRepository) CreateMessage(ctx context.Context, msg *domain.Message) error {
	params := sqlc.CreateMessageParams{
		ConversationID: msg.ConversationID,
		SenderID:       msg.SenderID,
		Content:        msg.Content,
		MessageType:    msg.MessageType,
		VoiceUrl:       msg.VoiceURL,
		CreatedAt:      toTimestamptz(msg.CreatedAt),
		ReadBy:         msg.ReadBy,
		Attachments:    msg.Attachments,
	}

	m, err := r.q(ctx).CreateMessage(ctx, params)
	if err != nil {
		return err
	}
	msg.ID = m.ID
	return nil
}

func (r *messagingRepository) DeleteMessage(ctx context.Context, id int64) error {
	return r.q(ctx).DeleteMessage(ctx, id)
}

func (r *messagingRepository) DeleteMessagesByConversationID(ctx context.Context, conversationID int64) error {
	return r.q(ctx).DeleteMessagesByConversationID(ctx, conversationID)
}

func (r *messagingRepository) AddUserToReadBy(ctx context.Context, messageID int64, userID int64) error {
	return r.q(ctx).AddUserToReadBy(ctx, sqlc.AddUserToReadByParams{
		MessageID: messageID,
		UserID:    userID,
	})
}

func (r *messagingRepository) MarkConversationRead(ctx context.Context, conversationID int64, userID int64) error {
	return r.q(ctx).MarkConversationRead(ctx, sqlc.MarkConversationReadParams{
		ConversationID: conversationID,
		UserID:         userID,
	})
}

func (r *messagingRepository) GetReactionByID(ctx context.Context, id int64) (*domain.Reaction, error) {
	re, err := r.q(ctx).GetReactionByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%w: %w", domain.ErrNotFound, err)
		}
		return nil, err
	}
	return &domain.Reaction{
		ID:        re.ID,
		MessageID: re.MessageID,
		UserID:    re.UserID,
		Emoji:     re.Emoji,
	}, nil
}

func (r *messagingRepository) CreateReaction(ctx context.Context, reaction *domain.Reaction) error {
	re, err := r.q(ctx).CreateReaction(ctx, sqlc.CreateReactionParams{
		MessageID: reaction.MessageID,
		UserID:    reaction.UserID,
		Emoji:     reaction.Emoji,
	})
	if err != nil {
		return err
	}
	reaction.ID = re.ID
	return nil
}

func (r *messagingRepository) DeleteReaction(ctx context.Context, id int64) error {
	return r.q(ctx).DeleteReaction(ctx, id)
}

func (r *messagingRepository) DeleteReactionByFields(ctx context.Context, messageID int64, userID int64, emoji string) error {
	return r.q(ctx).DeleteReactionByFields(ctx, sqlc.DeleteReactionByFieldsParams{
		MessageID: messageID,
		UserID:    userID,
		Emoji:     emoji,
	})
}

func (r *messagingRepository) CreateMention(ctx context.Context, mention *domain.Mention) error {
	m, err := r.q(ctx).CreateMention(ctx, sqlc.CreateMentionParams{
		MessageID:  mention.MessageID,
		Type:       mention.Type,
		ResourceID: mention.ResourceID,
		Text:       mention.Text,
	})
	if err != nil {
		return err
	}
	mention.ID = m.ID
	return nil
}

func sqlcNotificationToDomain(n sqlc.Notification) domain.Notification {
	return domain.Notification{
		ID:        n.ID,
		UserID:    n.UserID,
		Type:      n.Type,
		Message:   n.Message,
		Read:      n.Read,
		CreatedAt: toTime(n.CreatedAt),
		RelatedID: n.RelatedID,
	}
}

func (r *messagingRepository) GetNotifications(ctx context.Context, userID int64) ([]domain.Notification, error) {
	rows, err := r.q(ctx).GetNotificationsByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	result := make([]domain.Notification, len(rows))
	for i, row := range rows {
		result[i] = sqlcNotificationToDomain(row)
	}
	return result, nil
}

func (r *messagingRepository) CreateNotification(ctx context.Context, notification *domain.Notification) error {
	n, err := r.q(ctx).CreateNotification(ctx, sqlc.CreateNotificationParams{
		UserID:    notification.UserID,
		Type:      notification.Type,
		Message:   notification.Message,
		Read:      notification.Read,
		CreatedAt: toTimestamptz(notification.CreatedAt),
		RelatedID: notification.RelatedID,
	})
	if err != nil {
		return err
	}
	notification.ID = n.ID
	return nil
}

func (r *messagingRepository) MarkNotificationRead(ctx context.Context, id int64, userID int64) error {
	affected, err := r.q(ctx).MarkNotificationRead(ctx, sqlc.MarkNotificationReadParams{
		ID:     id,
		UserID: userID,
	})
	if err != nil {
		return err
	}
	if affected == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *messagingRepository) MarkNotificationReadByID(ctx context.Context, id int64) error {
	affected, err := r.q(ctx).MarkNotificationReadByID(ctx, id)
	if err != nil {
		return err
	}
	if affected == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *messagingRepository) MarkAllNotificationsRead(ctx context.Context, userID int64) error {
	return r.q(ctx).MarkAllNotificationsRead(ctx, userID)
}

func sqlcUserStatusToDomain(us sqlc.UserStatus) domain.UserStatus {
	return domain.UserStatus{
		ID:       us.ID,
		UserID:   us.UserID,
		IsOnline: us.IsOnline,
		LastSeen: toTime(us.LastSeen),
	}
}

func (r *messagingRepository) GetUserStatuses(ctx context.Context, userIDs []int64) ([]domain.UserStatus, error) {
	var rows []sqlc.UserStatus
	var err error
	q := r.q(ctx)
	if len(userIDs) > 0 {
		rows, err = q.GetUserStatusesByUserIDs(ctx, userIDs)
	} else {
		rows, err = q.GetUserStatuses(ctx)
	}
	if err != nil {
		return nil, err
	}

	result := make([]domain.UserStatus, len(rows))
	for i, us := range rows {
		result[i] = sqlcUserStatusToDomain(us)
	}
	return result, nil
}

func (r *messagingRepository) GetUserStatusByUserID(ctx context.Context, userID int64) (*domain.UserStatus, error) {
	us, err := r.q(ctx).GetUserStatusByUserID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	status := sqlcUserStatusToDomain(us)
	return &status, nil
}

func (r *messagingRepository) UpsertUserStatus(ctx context.Context, status *domain.UserStatus) error {
	us, err := r.q(ctx).UpsertUserStatus(ctx, sqlc.UpsertUserStatusParams{
		UserID:   status.UserID,
		IsOnline: status.IsOnline,
		LastSeen: toTimestamptz(status.LastSeen),
	})
	if err != nil {
		return err
	}
	status.ID = us.ID
	return nil
}

func (r *messagingRepository) SearchMessages(ctx context.Context, userID int64, query string, limit, offset int) ([]domain.Message, error) {
	if userID <= 0 {
		return nil, domain.ErrAccessDenied
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	rows, err := r.q(ctx).SearchMessagesWithUser(ctx, sqlc.SearchMessagesWithUserParams{
		UserID:    userID,
		Query:     query,
		LimitVal:  int32(limit),
		OffsetVal: int32(offset),
	})
	if err != nil {
		return nil, err
	}

	return r.populateMessagesRelations(ctx, rows)
}
