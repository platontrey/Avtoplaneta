package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"messaging-service/internal/config"
	"messaging-service/internal/domain"
	"messaging-service/internal/drom"
)

type mockMessagingService struct {
	mock.Mock
}

func (m *mockMessagingService) GetConversations(ctx context.Context, userID int64) ([]domain.Conversation, error) {
	args := m.Called(ctx, userID)
	return args.Get(0).([]domain.Conversation), args.Error(1)
}
func (m *mockMessagingService) GetConversation(ctx context.Context, id int64, userID int64) (*domain.Conversation, error) {
	args := m.Called(ctx, id, userID)
	if v := args.Get(0); v != nil {
		return v.(*domain.Conversation), args.Error(1)
	}
	return nil, args.Error(1)
}
func (m *mockMessagingService) CreateConversation(ctx context.Context, title string, participants []int64) (*domain.Conversation, error) {
	return nil, nil
}
func (m *mockMessagingService) UpdateConversation(ctx context.Context, id int64, title string, participants []int64) (*domain.Conversation, error) {
	return nil, nil
}
func (m *mockMessagingService) DeleteConversation(ctx context.Context, id int64) error { return nil }
func (m *mockMessagingService) GetMessages(ctx context.Context, conversationID int64, userID int64) ([]domain.Message, error) {
	args := m.Called(ctx, conversationID, userID)
	if v := args.Get(0); v != nil {
		return v.([]domain.Message), args.Error(1)
	}
	return nil, args.Error(1)
}
func (m *mockMessagingService) SendMessage(ctx context.Context, conversationID int64, senderID int64, content string, attachments []string) (*domain.Message, error) {
	args := m.Called(ctx, conversationID, senderID, content, attachments)
	if v := args.Get(0); v != nil {
		return v.(*domain.Message), args.Error(1)
	}
	return nil, args.Error(1)
}
func (m *mockMessagingService) SendVoiceMessage(ctx context.Context, conversationID int64, senderID int64, voiceURL string) (*domain.Message, error) {
	return nil, nil
}
func (m *mockMessagingService) DeleteMessage(ctx context.Context, id int64, userID int64) error {
	args := m.Called(ctx, id, userID)
	return args.Error(0)
}
func (m *mockMessagingService) DeleteMessageInternal(ctx context.Context, id int64) error {
	return nil
}
func (m *mockMessagingService) MarkMessageRead(ctx context.Context, messageID int64, userID int64) error {
	args := m.Called(ctx, messageID, userID)
	return args.Error(0)
}
func (m *mockMessagingService) MarkConversationRead(ctx context.Context, conversationID int64, userID int64) error {
	args := m.Called(ctx, conversationID, userID)
	return args.Error(0)
}
func (m *mockMessagingService) AddReaction(ctx context.Context, messageID int64, userID int64, emoji string) (*domain.Reaction, error) {
	args := m.Called(ctx, messageID, userID, emoji)
	if v := args.Get(0); v != nil {
		return v.(*domain.Reaction), args.Error(1)
	}
	return nil, args.Error(1)
}
func (m *mockMessagingService) RemoveReaction(ctx context.Context, reactionID int64, userID int64) error {
	return nil
}
func (m *mockMessagingService) RemoveReactionInternal(ctx context.Context, reactionID int64) error {
	return nil
}
func (m *mockMessagingService) GetNotifications(ctx context.Context, userID int64) ([]domain.Notification, error) {
	return nil, nil
}
func (m *mockMessagingService) MarkNotificationRead(ctx context.Context, id int64, userID int64) error {
	args := m.Called(ctx, id, userID)
	return args.Error(0)
}
func (m *mockMessagingService) MarkNotificationReadInternal(ctx context.Context, id int64) error {
	return nil
}
func (m *mockMessagingService) MarkAllNotificationsRead(ctx context.Context, userID int64) error {
	return nil
}
func (m *mockMessagingService) GetUserStatuses(ctx context.Context, userIDs []int64) ([]domain.UserStatus, error) {
	return nil, nil
}
func (m *mockMessagingService) UpdateUserStatus(ctx context.Context, userID int64, isOnline bool) error {
	return nil
}
func (m *mockMessagingService) GetUserStatus(ctx context.Context, userID int64) (*domain.UserStatus, error) {
	return nil, nil
}
func (m *mockMessagingService) SearchMessages(ctx context.Context, userID int64, query string, limit, offset int) ([]domain.Message, error) {
	return nil, nil
}
func (m *mockMessagingService) GetDromBriefs(ctx context.Context) ([]domain.DromDialog, error) {
	args := m.Called(ctx)
	return args.Get(0).([]domain.DromDialog), args.Error(1)
}
func (m *mockMessagingService) GetDromMessages(ctx context.Context, dialogID string) ([]domain.DromMessage, *domain.DromDialog, error) {
	return nil, nil, nil
}
func (m *mockMessagingService) SendDromMessage(ctx context.Context, dialogID string, content string) (*domain.DromMessage, error) {
	return nil, nil
}
func (m *mockMessagingService) GetDromAuthStatus(ctx context.Context) (map[string]interface{}, error) {
	return nil, nil
}
func (m *mockMessagingService) LoginDrom(ctx context.Context, req drom.LoginRequest) (map[string]interface{}, error) {
	args := m.Called(ctx, req)
	if v := args.Get(0); v != nil {
		return v.(map[string]interface{}), args.Error(1)
	}
	return nil, args.Error(1)
}
func (m *mockMessagingService) SaveDromSession(ctx context.Context, rawSession []byte) error {
	return nil
}
func (m *mockMessagingService) LogoutDrom(ctx context.Context) error {
	return m.Called(ctx).Error(0)
}

func setupMessagingTestRouter(m *mockMessagingService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := NewHandler(m, NewHub(), nil, &config.Config{MessagingServiceURL: "http://localhost:8084"})
	RegisterMessagingEndpoints(r.Group("/api/v1/messaging"), h)
	return r
}

func TestMessagingRoutes_RequireAuth(t *testing.T) {
	mockSvc := new(mockMessagingService)
	r := setupMessagingTestRouter(mockSvc)

	endpoints := [][2]string{
		{http.MethodGet, "/api/v1/messaging/conversations"},
		{http.MethodPut, "/api/v1/messaging/notifications/5/read"},
		{http.MethodGet, "/api/v1/messaging/drom/dialogs"},
		{http.MethodGet, "/api/v1/messaging/ws"},
	}

	for _, ep := range endpoints {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(ep[0], ep[1], nil)
		r.ServeHTTP(w, req)
		require.Equal(t, http.StatusUnauthorized, w.Code, "expected 401 for %s %s", ep[0], ep[1])
	}
}

func TestMarkNotificationRead_EnforcesOwnership(t *testing.T) {
	mockSvc := new(mockMessagingService)
	mockSvc.On("MarkNotificationRead", mock.Anything, int64(55), int64(7)).Return(domain.ErrNotFound)

	r := setupMessagingTestRouter(mockSvc)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/v1/messaging/notifications/55/read", nil)
	req.Header.Set("X-User-ID", "7")
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusNotFound, w.Code)
	mockSvc.AssertExpectations(t)
}

func TestDromDialogs_RequiresManagerOrAdminRole(t *testing.T) {
	mockSvc := new(mockMessagingService)
	r := setupMessagingTestRouter(mockSvc)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/messaging/drom/dialogs", nil)
	req.Header.Set("X-User-ID", "7")
	req.Header.Set("X-User-Role", "operator")
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusForbidden, w.Code)
}

func TestDromDialogs_DoesNotLeakInternalError(t *testing.T) {
	mockSvc := new(mockMessagingService)
	mockSvc.On("GetDromBriefs", mock.Anything).Return([]domain.DromDialog(nil), errors.New("secret cookie ring=abc123"))

	r := setupMessagingTestRouter(mockSvc)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/messaging/drom/dialogs", nil)
	req.Header.Set("X-User-ID", "7")
	req.Header.Set("X-User-Role", "manager")
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusInternalServerError, w.Code)
	require.NotContains(t, w.Body.String(), "secret cookie")
	require.NotContains(t, w.Body.String(), "ring=abc123")
	mockSvc.AssertExpectations(t)
}

func TestSendMessage_MapsErrorsSafely(t *testing.T) {
	mockSvc := new(mockMessagingService)
	mockSvc.On("SendMessage", mock.Anything, int64(10), int64(7), "hello", []string(nil)).Return(nil, errors.New("pq: duplicate key violates internal_idx"))

	r := setupMessagingTestRouter(mockSvc)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/messaging/conversations/10/messages", strings.NewReader(`{"content":"hello"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-User-ID", "7")
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusInternalServerError, w.Code)
	require.NotContains(t, w.Body.String(), "pq:")
	mockSvc.AssertExpectations(t)
}

func TestMarkMessageRead_And_AddReaction_MapAccessDenied(t *testing.T) {
	mockSvc := new(mockMessagingService)
	mockSvc.On("MarkMessageRead", mock.Anything, int64(12), int64(7)).Return(domain.ErrAccessDenied)
	mockSvc.On("AddReaction", mock.Anything, int64(12), int64(7), "👍").Return(nil, domain.ErrAccessDenied)
	mockSvc.On("MarkConversationRead", mock.Anything, int64(3), int64(7)).Return(nil)

	r := setupMessagingTestRouter(mockSvc)

	w1 := httptest.NewRecorder()
	req1 := httptest.NewRequest(http.MethodPut, "/api/v1/messaging/messages/12/read", nil)
	req1.Header.Set("X-User-ID", "7")
	r.ServeHTTP(w1, req1)
	require.Equal(t, http.StatusForbidden, w1.Code)

	w2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/messaging/messages/12/reactions", strings.NewReader(`{"emoji":"👍"}`))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("X-User-ID", "7")
	r.ServeHTTP(w2, req2)
	require.Equal(t, http.StatusForbidden, w2.Code)

	w3 := httptest.NewRecorder()
	req3 := httptest.NewRequest(http.MethodPut, "/api/v1/messaging/conversations/3/read", nil)
	req3.Header.Set("X-User-ID", "7")
	r.ServeHTTP(w3, req3)
	require.Equal(t, http.StatusOK, w3.Code)

	mockSvc.AssertExpectations(t)
}

func TestCheckWebSocketOrigin(t *testing.T) {
	t.Setenv("NODE_ENV", "production")
	t.Setenv("ALLOWED_ORIGINS", "https://app.avtoplaneta.ru")

	reqEvil := httptest.NewRequest(http.MethodGet, "https://app.avtoplaneta.ru/api/v1/messaging/ws", nil)
	reqEvil.Host = "app.avtoplaneta.ru"
	reqEvil.Header.Set("Origin", "https://evil.example.com")
	require.False(t, checkWebSocketOrigin(reqEvil))

	reqAllowed := httptest.NewRequest(http.MethodGet, "https://app.avtoplaneta.ru/api/v1/messaging/ws", nil)
	reqAllowed.Host = "app.avtoplaneta.ru"
	reqAllowed.Header.Set("Origin", "https://app.avtoplaneta.ru")
	require.True(t, checkWebSocketOrigin(reqAllowed))

	reqQueryMismatch := httptest.NewRequest(http.MethodGet, "/api/v1/messaging/ws?user_id=999", nil)
	reqQueryMismatch.Header.Set("X-User-ID", "7")
	mockSvc := new(mockMessagingService)
	r := setupMessagingTestRouter(mockSvc)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, reqQueryMismatch)
	require.Equal(t, http.StatusForbidden, w.Code)
}

func TestLoginDrom_PhoneAndTwoFactorValidation(t *testing.T) {
	mockSvc := new(mockMessagingService)
	mockSvc.On("LoginDrom", mock.Anything, drom.LoginRequest{
		Login: "+79991112233",
	}).Return(map[string]interface{}{"success": false, "need_code": true}, nil).Once()
	mockSvc.On("LoginDrom", mock.Anything, drom.LoginRequest{
		Login: "+79995556677",
		Phone: "+79995556677",
	}).Return(map[string]interface{}{"success": false, "need_code": true}, nil).Once()

	r := setupMessagingTestRouter(mockSvc)

	// 1. Passwordless login by phone number in login field
	w1 := httptest.NewRecorder()
	req1 := httptest.NewRequest(http.MethodPost, "/api/v1/messaging/drom/auth/login", strings.NewReader(`{"login":"+79991112233"}`))
	req1.Header.Set("Content-Type", "application/json")
	req1.Header.Set("X-User-ID", "7")
	req1.Header.Set("X-User-Role", "admin")
	r.ServeHTTP(w1, req1)
	require.Equal(t, http.StatusOK, w1.Code)
	require.Contains(t, w1.Body.String(), `"need_code":true`)

	// 2. Phone-only request falls back login = phone
	w2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/messaging/drom/auth/login", strings.NewReader(`{"phone":"+79995556677"}`))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("X-User-ID", "7")
	req2.Header.Set("X-User-Role", "manager")
	r.ServeHTTP(w2, req2)
	require.Equal(t, http.StatusOK, w2.Code)

	// 3. Non-phone login without password still rejected
	w3 := httptest.NewRecorder()
	req3 := httptest.NewRequest(http.MethodPost, "/api/v1/messaging/drom/auth/login", strings.NewReader(`{"login":"avto-planeta"}`))
	req3.Header.Set("Content-Type", "application/json")
	req3.Header.Set("X-User-ID", "7")
	req3.Header.Set("X-User-Role", "admin")
	r.ServeHTTP(w3, req3)
	require.Equal(t, http.StatusBadRequest, w3.Code)

	mockSvc.AssertExpectations(t)
}

func TestLogoutDrom_SuccessAndRoleEnforcement(t *testing.T) {
	mockSvc := new(mockMessagingService)
	mockSvc.On("LogoutDrom", mock.Anything).Return(nil).Once()

	r := setupMessagingTestRouter(mockSvc)

	// Operator cannot logout Drom
	w1 := httptest.NewRecorder()
	req1 := httptest.NewRequest(http.MethodPost, "/api/v1/messaging/drom/auth/logout", nil)
	req1.Header.Set("X-User-ID", "7")
	req1.Header.Set("X-User-Role", "operator")
	r.ServeHTTP(w1, req1)
	require.Equal(t, http.StatusForbidden, w1.Code)

	// Manager can logout Drom
	w2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/messaging/drom/auth/logout", nil)
	req2.Header.Set("X-User-ID", "7")
	req2.Header.Set("X-User-Role", "manager")
	r.ServeHTTP(w2, req2)
	require.Equal(t, http.StatusOK, w2.Code)
	require.Contains(t, w2.Body.String(), `"success":true`)

	mockSvc.AssertExpectations(t)
}
