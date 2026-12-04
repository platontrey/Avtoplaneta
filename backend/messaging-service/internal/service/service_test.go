package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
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

func newTestDromService(t *testing.T, baseURL string, existingSession string) (*messagingService, string) {
	t.Helper()
	target := filepath.Join(t.TempDir(), "drom_session.json")
	if existingSession != "" {
		require.NoError(t, os.WriteFile(target, []byte(existingSession), 0600))
	}
	svc := NewMessagingService(new(mockMessagingRepo), nil, target).(*messagingService)
	svc.dromBaseURL = baseURL
	return svc, target
}

func TestLoginDrom_PostRedirectToVerify_ReturnsCaptchaWithoutOverwritingSession(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/sign":
			http.SetCookie(w, &http.Cookie{Name: "ring", Value: "anon-ring", Path: "/"})
			http.SetCookie(w, &http.Cookie{Name: "ring_session", Value: "anon-sess", Path: "/"})
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<form method="POST" action="/sign"><input type="hidden" name="csrfToken" value="tok123"/></form>`))
		case r.Method == http.MethodPost && r.URL.Path == "/sign":
			http.Redirect(w, r, "/verify", http.StatusFound)
		case r.Method == http.MethodGet && r.URL.Path == "/verify":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<form method="POST" action="/verify"><input type="hidden" name="g-recaptcha-response" value=""/><button id="send-button">OK</button></form>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	initial := `{"cookies":[{"name":"uid","value":"existing-valid"}]}`
	svc, sessionPath := newTestDromService(t, srv.URL, initial)

	res, err := svc.LoginDrom(context.Background(), "avto-planeta", "secret", "")
	require.NoError(t, err)
	require.Equal(t, false, res["success"])
	require.Equal(t, true, res["captcha_required"])

	after, readErr := os.ReadFile(sessionPath)
	require.NoError(t, readErr)
	require.Equal(t, initial, string(after))
}

func TestLoginDrom_SuccessAndVerified(t *testing.T) {
	var receivedLogin string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/sign":
			http.SetCookie(w, &http.Cookie{Name: "ring", Value: "anon-ring", Path: "/"})
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<form method="POST" action="/sign"><input type="hidden" name="csrfToken" value="tok123"/></form>`))
		case r.Method == http.MethodPost && r.URL.Path == "/sign":
			require.NoError(t, r.ParseForm())
			receivedLogin = r.FormValue("sign")
			require.Equal(t, "tok123", r.FormValue("csrfToken"))
			require.Equal(t, "secret", r.FormValue("password"))
			http.SetCookie(w, &http.Cookie{Name: "uid", Value: "998877", Path: "/"})
			http.SetCookie(w, &http.Cookie{Name: "login", Value: "avto-planeta", Path: "/"})
			http.Redirect(w, r, "/personal/", http.StatusFound)
		case r.Method == http.MethodGet && r.URL.Path == "/personal/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<html><body>Личный кабинет</body></html>`))
		case r.Method == http.MethodGet && r.URL.Path == "/personal/messaging/inbox-list":
			c, err := r.Cookie("uid")
			require.NoError(t, err)
			require.Equal(t, "998877", c.Value)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"briefs":[]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	svc, _ := newTestDromService(t, srv.URL, "")
	res, err := svc.LoginDrom(context.Background(), "avto-planeta", "secret", "")
	require.NoError(t, err)
	require.Equal(t, true, res["success"])
	require.Equal(t, "avto-planeta", receivedLogin)

	saved, err := svc.readSessionFile()
	require.NoError(t, err)
	var names []string
	for _, c := range saved.Cookies {
		names = append(names, c.Name)
	}
	require.Contains(t, names, "uid")
	require.Contains(t, names, "login")
}

func TestLoginDrom_AuthCookieButVerificationFails_DoesNotOverwriteSession(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/sign":
			http.SetCookie(w, &http.Cookie{Name: "ring", Value: "anon-ring", Path: "/"})
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<form method="POST" action="/sign"><input type="hidden" name="csrfToken" value="tok123"/></form>`))
		case r.Method == http.MethodPost && r.URL.Path == "/sign":
			http.SetCookie(w, &http.Cookie{Name: "uid", Value: "stale-uid", Path: "/"})
			http.Redirect(w, r, "/personal/", http.StatusFound)
		case r.Method == http.MethodGet && r.URL.Path == "/personal/":
			_, _ = w.Write([]byte(`<html><body>OK</body></html>`))
		case r.Method == http.MethodGet && r.URL.Path == "/personal/messaging/inbox-list":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<!DOCTYPE html><html><body>Please login</body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	initial := `{"cookies":[{"name":"uid","value":"existing-valid"}]}`
	svc, sessionPath := newTestDromService(t, srv.URL, initial)

	res, err := svc.LoginDrom(context.Background(), "avto-planeta", "secret", "")
	require.NoError(t, err)
	require.Equal(t, false, res["success"])

	after, readErr := os.ReadFile(sessionPath)
	require.NoError(t, readErr)
	require.Equal(t, initial, string(after))
}

func TestLoginDrom_TwoFactorFlow(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/sign":
			http.SetCookie(w, &http.Cookie{Name: "ring", Value: "anon-ring", Path: "/"})
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<form method="POST" action="/sign"><input type="hidden" name="csrfToken" value="csrf1"/></form>`))
		case r.Method == http.MethodPost && r.URL.Path == "/sign":
			http.SetCookie(w, &http.Cookie{Name: "twofa_cookie", Value: "pending-999", Path: "/"})
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<form method="POST" action="/sign/confirm">
				<input type="hidden" name="csrfToken" value="csrf2"/>
				<input type="hidden" name="stepToken" value="step-xyz"/>
				<input type="text" name="code"/>
			</form>`))
		case r.Method == http.MethodPost && r.URL.Path == "/sign/confirm":
			c, err := r.Cookie("twofa_cookie")
			require.NoError(t, err)
			require.Equal(t, "pending-999", c.Value)
			require.NoError(t, r.ParseForm())
			require.Equal(t, "csrf2", r.FormValue("csrfToken"))
			require.Equal(t, "step-xyz", r.FormValue("stepToken"))
			require.Equal(t, "123456", r.FormValue("code"))

			http.SetCookie(w, &http.Cookie{Name: "uid", Value: "777", Path: "/"})
			http.Redirect(w, r, "/personal/", http.StatusFound)
		case r.Method == http.MethodGet && r.URL.Path == "/personal/":
			_, _ = w.Write([]byte(`<html><body>OK</body></html>`))
		case r.Method == http.MethodGet && r.URL.Path == "/personal/messaging/inbox-list":
			c, err := r.Cookie("uid")
			require.NoError(t, err)
			require.Equal(t, "777", c.Value)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"briefs":[{"dialogId":1,"interlocutor":"Ivan"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	svc, _ := newTestDromService(t, srv.URL, "")

	res1, err := svc.LoginDrom(context.Background(), "+7 (999) 111-22-33", "secret", "")
	require.NoError(t, err)
	require.Equal(t, false, res1["success"])
	require.Equal(t, true, res1["need_code"])

	res2, err := svc.LoginDrom(context.Background(), "+7 (999) 111-22-33", "secret", "123456")
	require.NoError(t, err)
	require.Equal(t, true, res2["success"])

	saved, err := svc.readSessionFile()
	require.NoError(t, err)
	require.NotEmpty(t, saved.Cookies)
}

func TestLoginDrom_ExpiredTwoFactorSession(t *testing.T) {
	svc, _ := newTestDromService(t, "http://127.0.0.1:1", "")
	res, err := svc.LoginDrom(context.Background(), "+79991112233", "secret", "123456")
	require.NoError(t, err)
	require.Equal(t, false, res["success"])
	msg, ok := res["error"].(string)
	require.True(t, ok)
	require.True(t, strings.Contains(msg, "истекла"))
}

func TestSaveDromSession_DoesNotOverwriteOnInvalidCookies(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!DOCTYPE html><html><body>Login required</body></html>`))
	}))
	defer srv.Close()

	initial := `{"cookies":[{"name":"uid","value":"existing-valid"}]}`
	svc, sessionPath := newTestDromService(t, srv.URL, initial)

	err := svc.SaveDromSession(context.Background(), []byte("ring=bad-token; ring_session=bad"))
	require.Error(t, err)

	after, readErr := os.ReadFile(sessionPath)
	require.NoError(t, readErr)
	require.Equal(t, initial, string(after))
}
