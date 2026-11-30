package service

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"messaging-service/internal/domain"
)

type mockMessagingRepo struct {
	mock.Mock
}

func (m *mockMessagingRepo) RunInTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func (m *mockMessagingRepo) GetConversations(ctx context.Context, userID int64) ([]domain.Conversation, error) {
	args := m.Called(ctx, userID)
	return args.Get(0).([]domain.Conversation), args.Error(1)
}
func (m *mockMessagingRepo) GetConversation(ctx context.Context, id int64) (*domain.Conversation, error) {
	args := m.Called(ctx, id)
	if v := args.Get(0); v != nil {
		return v.(*domain.Conversation), args.Error(1)
	}
	return nil, args.Error(1)
}
func (m *mockMessagingRepo) CreateConversation(ctx context.Context, conv *domain.Conversation) error {
	return m.Called(ctx, conv).Error(0)
}
func (m *mockMessagingRepo) UpdateConversation(ctx context.Context, id int64, title string, participants []int64) (*domain.Conversation, error) {
	args := m.Called(ctx, id, title, participants)
	if v := args.Get(0); v != nil {
		return v.(*domain.Conversation), args.Error(1)
	}
	return nil, args.Error(1)
}
func (m *mockMessagingRepo) UpdateConversationLastMessage(ctx context.Context, id int64, lastMessageAt time.Time, lastMessage string) error {
	return m.Called(ctx, id, lastMessageAt, lastMessage).Error(0)
}
func (m *mockMessagingRepo) DeleteConversation(ctx context.Context, id int64) error {
	return m.Called(ctx, id).Error(0)
}
func (m *mockMessagingRepo) GetMessages(ctx context.Context, conversationID int64) ([]domain.Message, error) {
	args := m.Called(ctx, conversationID)
	if v := args.Get(0); v != nil {
		return v.([]domain.Message), args.Error(1)
	}
	return nil, args.Error(1)
}
func (m *mockMessagingRepo) GetMessageByID(ctx context.Context, id int64) (*domain.Message, error) {
	args := m.Called(ctx, id)
	if v := args.Get(0); v != nil {
		return v.(*domain.Message), args.Error(1)
	}
	return nil, args.Error(1)
}
func (m *mockMessagingRepo) CreateMessage(ctx context.Context, msg *domain.Message) error {
	return m.Called(ctx, msg).Error(0)
}
func (m *mockMessagingRepo) DeleteMessage(ctx context.Context, id int64) error {
	return m.Called(ctx, id).Error(0)
}
func (m *mockMessagingRepo) DeleteMessagesByConversationID(ctx context.Context, conversationID int64) error {
	return m.Called(ctx, conversationID).Error(0)
}
func (m *mockMessagingRepo) AddUserToReadBy(ctx context.Context, messageID int64, userID int64) error {
	return m.Called(ctx, messageID, userID).Error(0)
}
func (m *mockMessagingRepo) MarkConversationRead(ctx context.Context, conversationID int64, userID int64) error {
	return m.Called(ctx, conversationID, userID).Error(0)
}
func (m *mockMessagingRepo) GetReactionByID(ctx context.Context, id int64) (*domain.Reaction, error) {
	args := m.Called(ctx, id)
	if v := args.Get(0); v != nil {
		return v.(*domain.Reaction), args.Error(1)
	}
	return nil, args.Error(1)
}
func (m *mockMessagingRepo) CreateReaction(ctx context.Context, reaction *domain.Reaction) error {
	return m.Called(ctx, reaction).Error(0)
}
func (m *mockMessagingRepo) DeleteReaction(ctx context.Context, id int64) error {
	return m.Called(ctx, id).Error(0)
}
func (m *mockMessagingRepo) DeleteReactionByFields(ctx context.Context, messageID int64, userID int64, emoji string) error {
	return m.Called(ctx, messageID, userID, emoji).Error(0)
}
func (m *mockMessagingRepo) CreateMention(ctx context.Context, mention *domain.Mention) error {
	return m.Called(ctx, mention).Error(0)
}
func (m *mockMessagingRepo) GetNotifications(ctx context.Context, userID int64) ([]domain.Notification, error) {
	return nil, nil
}
func (m *mockMessagingRepo) CreateNotification(ctx context.Context, notification *domain.Notification) error {
	return nil
}
func (m *mockMessagingRepo) MarkNotificationRead(ctx context.Context, id int64, userID int64) error {
	return nil
}
func (m *mockMessagingRepo) MarkNotificationReadByID(ctx context.Context, id int64) error {
	return nil
}
func (m *mockMessagingRepo) MarkAllNotificationsRead(ctx context.Context, userID int64) error {
	return nil
}
func (m *mockMessagingRepo) GetUserStatuses(ctx context.Context, userIDs []int64) ([]domain.UserStatus, error) {
	return nil, nil
}
func (m *mockMessagingRepo) GetUserStatusByUserID(ctx context.Context, userID int64) (*domain.UserStatus, error) {
	return nil, nil
}
func (m *mockMessagingRepo) UpsertUserStatus(ctx context.Context, status *domain.UserStatus) error {
	return nil
}
func (m *mockMessagingRepo) SearchMessages(ctx context.Context, userID int64, query string, limit, offset int) ([]domain.Message, error) {
	args := m.Called(ctx, userID, query, limit, offset)
	if v := args.Get(0); v != nil {
		return v.([]domain.Message), args.Error(1)
	}
	return nil, args.Error(1)
}

func TestMessagingService_EnforcesParticipantMembership(t *testing.T) {
	ctx := context.Background()
	repo := new(mockMessagingRepo)
	svc := NewMessagingService(repo, nil, "")

	conv := &domain.Conversation{ID: 10, Participants: []int64{1, 2}}
	msg := &domain.Message{ID: 99, ConversationID: 10, SenderID: 1}

	repo.On("GetConversation", ctx, int64(10)).Return(conv, nil)
	repo.On("GetMessageByID", ctx, int64(99)).Return(msg, nil)

	_, err := svc.GetMessages(ctx, 10, 999)
	require.ErrorIs(t, err, domain.ErrAccessDenied)

	err = svc.MarkMessageRead(ctx, 99, 999)
	require.ErrorIs(t, err, domain.ErrAccessDenied)

	err = svc.MarkConversationRead(ctx, 10, 999)
	require.ErrorIs(t, err, domain.ErrAccessDenied)

	_, err = svc.AddReaction(ctx, 99, 999, "👍")
	require.ErrorIs(t, err, domain.ErrAccessDenied)

	_, err = svc.AddReaction(ctx, 99, 1, "   ")
	require.ErrorIs(t, err, domain.ErrInvalidInput)

	_, err = svc.SearchMessages(ctx, 0, "test", 10, 0)
	require.ErrorIs(t, err, domain.ErrAccessDenied)
}

func TestValidateDromHTTPResponse_RejectsLoginAndCaptcha(t *testing.T) {
	u, _ := url.Parse("https://my.drom.ru/sign")
	err := validateDromHTTPResponse(&http.Response{Request: &http.Request{URL: u}}, []byte(`{}`))
	require.Error(t, err)

	err = validateDromHTTPResponse(nil, []byte(`<!DOCTYPE html><html><body>Login</body></html>`))
	require.Error(t, err)

	err = validateDromHTTPResponse(nil, []byte(`<form action="/sign"><input name="csrfToken" value="x"></form>`))
	require.Error(t, err)

	err = validateDromHTTPResponse(nil, []byte(`{"briefs":[]}`))
	require.NoError(t, err)
}

func TestWriteSessionAtomic(t *testing.T) {
	tmpDir := t.TempDir()
	target := filepath.Join(tmpDir, "drom_session.json")
	svc := NewMessagingService(new(mockMessagingRepo), nil, target).(*messagingService)

	payload := []byte(`{"cookies":[{"name":"ring","value":"abc"}]}`)
	require.NoError(t, svc.writeSessionAtomic(payload))

	readBack, err := os.ReadFile(target)
	require.NoError(t, err)
	require.Equal(t, payload, readBack)

	session, err := svc.readSessionFile()
	require.NoError(t, err)
	require.Len(t, session.Cookies, 1)
	require.Equal(t, "ring", session.Cookies[0].Name)
}
