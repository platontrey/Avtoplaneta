package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"

	"auth-service/internal/config"
	"auth-service/internal/domain"
	"auth-service/internal/repository"
	"auth-service/internal/security"
	"auth-service/internal/service"
)

type HandlersTestSuite struct {
	suite.Suite
	mockService  *service.MockAuthService
	mockUserRepo *repository.MockUserRepository
	handler      *Handler
	router       *gin.Engine
}

func (suite *HandlersTestSuite) SetupTest() {
	gin.SetMode(gin.TestMode)
	suite.mockService = new(service.MockAuthService)
	suite.mockUserRepo = new(repository.MockUserRepository)

	cfg := &config.Config{
		JWTSecret:       "test-secret-32-chars-minimum!!",
		PartsServiceURL: "http://localhost:8081",
		GoogleClientID:  "test-google-client-id",
	}

	sessionStore, _ := security.NewCookieSessionStore("test-session-secret-32-bytes-long!!")
	csrfManager := security.NewCSRFManager()

	suite.handler = NewHandler(suite.mockService, sessionStore, csrfManager, suite.mockUserRepo, cfg)
	suite.router = gin.New()
	SetupRoutes(suite.router, suite.handler)
}

func (suite *HandlersTestSuite) TearDownTest() {
	suite.mockService.AssertExpectations(suite.T())
	suite.mockUserRepo.AssertExpectations(suite.T())
}

// ─── Public endpoint tests (through router) ─────────────────────────────────

func (suite *HandlersTestSuite) TestHealthEndpoint() {
	req, _ := http.NewRequest("GET", "/health", nil)
	w := httptest.NewRecorder()
	suite.router.ServeHTTP(w, req)
	assert.Equal(suite.T(), http.StatusOK, w.Code)
}

func (suite *HandlersTestSuite) TestUserLoginHandler_Success() {
	user := &domain.User{ID: 1, Email: "test@example.com", Name: "Test", Role: "operator"}
	suite.mockService.On("AuthenticateUser", mock.Anything, "test@example.com", "password123").Return(user, nil)
	suite.mockService.On("GenerateCSRFToken", mock.Anything, mock.Anything).Return("mock-csrf-token", nil)

	jsonData, _ := json.Marshal(map[string]string{"email": "test@example.com", "password": "password123"})
	req, _ := http.NewRequest("POST", "/auth/login", bytes.NewBuffer(jsonData))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	suite.router.ServeHTTP(w, req)

	assert.Equal(suite.T(), http.StatusOK, w.Code)
	assert.Equal(suite.T(), "mock-csrf-token", w.Header().Get("X-CSRF-Token"))
}

func (suite *HandlersTestSuite) TestUserLoginHandler_Unauthorized() {
	suite.mockService.On("AuthenticateUser", mock.Anything, "test@example.com", "wrong").Return(nil, assert.AnError)
	jsonData, _ := json.Marshal(map[string]string{"email": "test@example.com", "password": "wrong"})
	req, _ := http.NewRequest("POST", "/auth/login", bytes.NewBuffer(jsonData))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	suite.router.ServeHTTP(w, req)
	assert.Equal(suite.T(), http.StatusUnauthorized, w.Code)
	assert.NotContains(suite.T(), w.Body.String(), assert.AnError.Error())
}

func (suite *HandlersTestSuite) TestUserLoginHandler_EmptyFields() {
	req, _ := http.NewRequest("POST", "/auth/login", bytes.NewBufferString(`{}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	suite.router.ServeHTTP(w, req)
	assert.Equal(suite.T(), http.StatusBadRequest, w.Code)
}

func (suite *HandlersTestSuite) TestLogoutHandler() {
	req, _ := http.NewRequest("POST", "/auth/logout", nil)
	w := httptest.NewRecorder()
	suite.router.ServeHTTP(w, req)
	assert.Equal(suite.T(), http.StatusOK, w.Code)
}

func (suite *HandlersTestSuite) TestLogoutHandler_BearerRevokesToken() {
	user := &domain.User{ID: 15, Email: "bearer@example.com", Role: "operator", TokenVersion: 1}
	access, _, err := security.GenerateJWTTokens(user, suite.handler.config.JWTSecret)
	suite.Require().NoError(err)

	suite.mockService.On("Logout", mock.Anything, int64(15)).Return(nil).Once()

	req, _ := http.NewRequest("POST", "/auth/logout", nil)
	req.Header.Set("Authorization", "Bearer "+access)
	w := httptest.NewRecorder()
	suite.router.ServeHTTP(w, req)
	assert.Equal(suite.T(), http.StatusOK, w.Code)
}

func (suite *HandlersTestSuite) TestGetCurrentUserHandler_NoAuth() {
	req, _ := http.NewRequest("GET", "/auth/me", nil)
	w := httptest.NewRecorder()
	suite.router.ServeHTTP(w, req)
	assert.Equal(suite.T(), http.StatusUnauthorized, w.Code)
}

func (suite *HandlersTestSuite) TestProtectedProfileRoutes_RequireAuth() {
	endpoints := []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/auth/avatar"},
		{http.MethodDelete, "/auth/avatar"},
		{http.MethodPost, "/api/users/me/password"},
		{http.MethodPost, "/api/users/me/avatar"},
		{http.MethodDelete, "/api/users/me/avatar"},
	}

	for _, ep := range endpoints {
		req, _ := http.NewRequest(ep.method, ep.path, nil)
		w := httptest.NewRecorder()
		suite.router.ServeHTTP(w, req)
		assert.Equal(suite.T(), http.StatusUnauthorized, w.Code, "%s %s must require auth", ep.method, ep.path)
	}
}

func (suite *HandlersTestSuite) TestRefreshTokenHandler_SecurityChecks() {
	user := &domain.User{ID: 21, Email: "r@example.com", Role: "operator", TokenVersion: 2}
	access, refresh, err := security.GenerateJWTTokens(user, suite.handler.config.JWTSecret)
	suite.Require().NoError(err)

	// 1. Access token rejected at /auth/refresh
	badBody, _ := json.Marshal(map[string]string{"refresh_token": access})
	reqBad, _ := http.NewRequest("POST", "/auth/refresh", bytes.NewBuffer(badBody))
	reqBad.Header.Set("Content-Type", "application/json")
	wBad := httptest.NewRecorder()
	suite.router.ServeHTTP(wBad, reqBad)
	assert.Equal(suite.T(), http.StatusUnauthorized, wBad.Code)

	// 2. Revoked token_version rejected
	suite.mockService.On("GetCurrentUser", mock.Anything, int64(21)).Return(&domain.User{ID: 21, TokenVersion: 3}, nil).Once()
	revBody, _ := json.Marshal(map[string]string{"refresh_token": refresh})
	reqRev, _ := http.NewRequest("POST", "/auth/refresh", bytes.NewBuffer(revBody))
	reqRev.Header.Set("Content-Type", "application/json")
	wRev := httptest.NewRecorder()
	suite.router.ServeHTTP(wRev, reqRev)
	assert.Equal(suite.T(), http.StatusUnauthorized, wRev.Code)

	// 3. Valid refresh token succeeds
	suite.mockService.On("GetCurrentUser", mock.Anything, int64(21)).Return(user, nil).Once()
	reqOk, _ := http.NewRequest("POST", "/auth/refresh", bytes.NewBuffer(revBody))
	reqOk.Header.Set("Content-Type", "application/json")
	wOk := httptest.NewRecorder()
	suite.router.ServeHTTP(wOk, reqOk)
	assert.Equal(suite.T(), http.StatusOK, wOk.Code)
}

func (suite *HandlersTestSuite) TestRefreshTokenHandler_EmptyToken() {
	req, _ := http.NewRequest("POST", "/auth/refresh", bytes.NewBufferString(`{}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	suite.router.ServeHTTP(w, req)
	assert.Equal(suite.T(), http.StatusBadRequest, w.Code)
}

func (suite *HandlersTestSuite) TestInternalLogUserActivityHandler_NoUserID() {
	req, _ := http.NewRequest("POST", "/internal/log-activity", bytes.NewBufferString(`{"action":"test"}`))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "127.0.0.1:12345"
	w := httptest.NewRecorder()
	suite.router.ServeHTTP(w, req)
	assert.Equal(suite.T(), http.StatusBadRequest, w.Code)
}

func (suite *HandlersTestSuite) TestInternalEndpoints_AccessControl() {
	// Публичный IP должен получать 403 Forbidden
	reqExternal, _ := http.NewRequest("GET", "/internal/users", nil)
	reqExternal.RemoteAddr = "203.0.113.1:54321"
	wExternal := httptest.NewRecorder()
	suite.router.ServeHTTP(wExternal, reqExternal)
	assert.Equal(suite.T(), http.StatusForbidden, wExternal.Code)

	// Внутренний IP Docker-сети (RFC1918) должен пропускаться
	suite.mockService.On("GetUsers", mock.Anything).Return([]domain.User{}, nil).Once()
	reqDocker, _ := http.NewRequest("GET", "/internal/users", nil)
	reqDocker.RemoteAddr = "172.18.0.5:54321"
	wDocker := httptest.NewRecorder()
	suite.router.ServeHTTP(wDocker, reqDocker)
	assert.Equal(suite.T(), http.StatusOK, wDocker.Code)
}

// ─── Admin handler tests (called directly, middleware bypassed) ──────────────

func newTestContext(method, path string, body []byte) (*gin.Context, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(method, path, nil)
	if body != nil {
		req = httptest.NewRequest(method, path, bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")
	}
	c.Request = req
	return c, w
}

func (suite *HandlersTestSuite) TestCreateUserHandler_Success() {
	req := CreateUserRequest{
		Email:    "new@example.com",
		Name:     "New",
		Password: "password123",
		Role:     "operator",
	}
	input := domain.CreateUserInput{
		Email:    "new@example.com",
		Name:     "New",
		Password: "password123",
		Role:     "operator",
	}
	expected := &domain.User{ID: 2, Email: "new@example.com", Name: "New", Role: "operator"}
	suite.mockService.On("CreateUser", mock.Anything, input).Return(expected, nil)

	jsonData, _ := json.Marshal(req)
	c, w := newTestContext("POST", "/admin/users", jsonData)
	suite.handler.CreateUserHandler(c)

	assert.Equal(suite.T(), http.StatusCreated, w.Code)
}

func (suite *HandlersTestSuite) TestCreateUserHandler_Duplicate() {
	req := CreateUserRequest{Email: "exists@example.com", Name: "Exists", Password: "password123", Role: "operator"}
	input := domain.CreateUserInput{Email: "exists@example.com", Name: "Exists", Password: "password123", Role: "operator"}
	suite.mockService.On("CreateUser", mock.Anything, input).Return(nil, domain.NewDomainError(domain.ErrConflict, "пользователь с таким email уже существует"))

	jsonData, _ := json.Marshal(req)
	c, w := newTestContext("POST", "/admin/users", jsonData)
	suite.handler.CreateUserHandler(c)

	assert.Equal(suite.T(), http.StatusConflict, w.Code)
}

func (suite *HandlersTestSuite) TestCreateUserHandler_InternalErrorNoLeak() {
	req := CreateUserRequest{Email: "err@example.com", Name: "Err", Password: "password123", Role: "operator"}
	input := domain.CreateUserInput{Email: "err@example.com", Name: "Err", Password: "password123", Role: "operator"}
	suite.mockService.On("CreateUser", mock.Anything, input).Return(nil, errors.New("pq: secret db schema detail"))

	jsonData, _ := json.Marshal(req)
	c, w := newTestContext("POST", "/admin/users", jsonData)
	suite.handler.CreateUserHandler(c)

	assert.Equal(suite.T(), http.StatusInternalServerError, w.Code)
	assert.NotContains(suite.T(), w.Body.String(), "secret db schema detail")
}

func (suite *HandlersTestSuite) TestGetUsersHandler_Success() {
	users := []domain.User{
		{ID: 1, Email: "user1@example.com", Name: "User 1"},
		{ID: 2, Email: "user2@example.com", Name: "User 2"},
	}
	suite.mockService.On("GetUsers", mock.Anything).Return(users, nil)

	c, w := newTestContext("GET", "/admin/users", nil)
	suite.handler.GetUsersHandler(c)

	assert.Equal(suite.T(), http.StatusOK, w.Code)
	var response map[string][]domain.User
	err := json.Unmarshal(w.Body.Bytes(), &response)
	assert.NoError(suite.T(), err)
	assert.Len(suite.T(), response["users"], 2)
}

func (suite *HandlersTestSuite) TestGetUsersHandler_Empty() {
	suite.mockService.On("GetUsers", mock.Anything).Return([]domain.User{}, nil)

	c, w := newTestContext("GET", "/admin/users", nil)
	suite.handler.GetUsersHandler(c)

	assert.Equal(suite.T(), http.StatusOK, w.Code)
	var response map[string][]domain.User
	err := json.Unmarshal(w.Body.Bytes(), &response)
	assert.NoError(suite.T(), err)
	assert.Empty(suite.T(), response["users"])
}

func (suite *HandlersTestSuite) TestUpdateUserHandler_Success() {
	req := UpdateUserRequest{Name: "Updated", Role: "admin"}
	input := domain.UpdateUserInput{Name: "Updated", Role: "admin"}
	expected := &domain.User{ID: 1, Name: "Updated", Email: "test@example.com", Role: "admin"}
	suite.mockService.On("UpdateUser", mock.Anything, int64(1), input).Return(expected, nil)

	jsonData, _ := json.Marshal(req)
	c, w := newTestContext("PUT", "/admin/users/1", jsonData)
	c.Params = gin.Params{{Key: "id", Value: "1"}}
	suite.handler.UpdateUserHandler(c)

	assert.Equal(suite.T(), http.StatusOK, w.Code)
	var response domain.User
	err := json.Unmarshal(w.Body.Bytes(), &response)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), "Updated", response.Name)
}

func (suite *HandlersTestSuite) TestUpdateUserHandler_InvalidID() {
	c, w := newTestContext("PUT", "/admin/users/abc", []byte(`{"name":"test"}`))
	c.Params = gin.Params{{Key: "id", Value: "abc"}}
	suite.handler.UpdateUserHandler(c)
	assert.Equal(suite.T(), http.StatusBadRequest, w.Code)
}

func (suite *HandlersTestSuite) TestUpdateUserHandler_NotFound() {
	req := UpdateUserRequest{Name: "Updated"}
	input := domain.UpdateUserInput{Name: "Updated"}
	suite.mockService.On("UpdateUser", mock.Anything, int64(999), input).Return(nil, domain.NewDomainError(domain.ErrNotFound, "пользователь не найден"))

	jsonData, _ := json.Marshal(req)
	c, w := newTestContext("PUT", "/admin/users/999", jsonData)
	c.Params = gin.Params{{Key: "id", Value: "999"}}
	suite.handler.UpdateUserHandler(c)

	assert.Equal(suite.T(), http.StatusNotFound, w.Code)
}

func (suite *HandlersTestSuite) TestDeleteUserHandler_Success() {
	suite.mockService.On("DeleteUser", mock.Anything, int64(1)).Return(nil)

	c, w := newTestContext("DELETE", "/admin/users/1", nil)
	c.Params = gin.Params{{Key: "id", Value: "1"}}
	suite.handler.DeleteUserHandler(c)

	assert.Equal(suite.T(), http.StatusOK, w.Code)
}

func (suite *HandlersTestSuite) TestDeleteUserHandler_InvalidID() {
	c, w := newTestContext("DELETE", "/admin/users/abc", nil)
	c.Params = gin.Params{{Key: "id", Value: "abc"}}
	suite.handler.DeleteUserHandler(c)
	assert.Equal(suite.T(), http.StatusBadRequest, w.Code)
}

func (suite *HandlersTestSuite) TestGetServerStatusHandler() {
	suite.mockService.On("GetTotalUsersCount", mock.Anything).Return(5, nil)

	c, w := newTestContext("GET", "/admin/status", nil)
	suite.handler.GetServerStatusHandler(c)

	assert.Equal(suite.T(), http.StatusOK, w.Code)
}

func (suite *HandlersTestSuite) TestGetServerLogsHandler() {
	c, w := newTestContext("GET", "/admin/logs", nil)
	suite.handler.GetServerLogsHandler(c)

	assert.Equal(suite.T(), http.StatusOK, w.Code)
	var response map[string][]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &response)
	assert.NoError(suite.T(), err)
	assert.NotEmpty(suite.T(), response["logs"])
}

func (suite *HandlersTestSuite) TestGetUserActivityLogsHandler() {
	filters := domain.ActivityLogFilters{
		Action: "login",
		Limit:  100,
	}
	logs := []domain.UserActivityLog{
		{ID: 1, UserID: 1, Action: "login", ResourceType: "user", CreatedAt: time.Now()},
	}
	page := domain.ActivityLogPage{Logs: logs, NextCursor: "next-tok", HasMore: true}
	suite.mockService.On("GetUserActivityLogs", mock.Anything, filters).Return(page, nil)

	c, w := newTestContext("GET", "/admin/user-activity-logs?action=login", nil)
	c.Request = httptest.NewRequest("GET", "/admin/user-activity-logs?action=login", nil)
	suite.handler.GetUserActivityLogsHandler(c)

	assert.Equal(suite.T(), http.StatusOK, w.Code)
	var response struct {
		Logs       []domain.UserActivityLog `json:"logs"`
		NextCursor string                   `json:"next_cursor"`
		HasMore    bool                     `json:"has_more"`
	}
	err := json.Unmarshal(w.Body.Bytes(), &response)
	assert.NoError(suite.T(), err)
	assert.Len(suite.T(), response.Logs, 1)
	assert.Equal(suite.T(), "login", response.Logs[0].Action)
	assert.Equal(suite.T(), "next-tok", response.NextCursor)
	assert.True(suite.T(), response.HasMore)
}

func (suite *HandlersTestSuite) TestGetUserActivityLogsHandler_WithUserID() {
	userID := int64(1)
	filters := domain.ActivityLogFilters{
		UserID: &userID,
		Limit:  100,
	}
	logs := []domain.UserActivityLog{
		{ID: 1, UserID: 1, Action: "create_part", ResourceType: "part", CreatedAt: time.Now()},
	}
	suite.mockService.On("GetUserActivityLogs", mock.Anything, filters).Return(domain.ActivityLogPage{Logs: logs}, nil)

	c, w := newTestContext("GET", "/admin/user-activity-logs?user_id=1", nil)
	c.Request = httptest.NewRequest("GET", "/admin/user-activity-logs?user_id=1", nil)
	suite.handler.GetUserActivityLogsHandler(c)

	assert.Equal(suite.T(), http.StatusOK, w.Code)
	var response struct {
		Logs []domain.UserActivityLog `json:"logs"`
	}
	err := json.Unmarshal(w.Body.Bytes(), &response)
	assert.NoError(suite.T(), err)
	assert.Len(suite.T(), response.Logs, 1)
}

func (suite *HandlersTestSuite) TestGoogleMobileAuthHandler_Success() {
	mockGoogleServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(suite.T(), "GET", r.Method)
		assert.Equal(suite.T(), "test-id-token", r.URL.Query().Get("id_token"))

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"aud": "test-google-client-id",
			"email": "test-google@example.com",
			"email_verified": "true",
			"name": "Google User"
		}`))
	}))
	defer mockGoogleServer.Close()

	oldURL := googleTokenInfoURL
	googleTokenInfoURL = mockGoogleServer.URL
	defer func() { googleTokenInfoURL = oldURL }()

	user := &domain.User{ID: 10, Email: "test-google@example.com", Name: "Google User", Role: "operator"}
	suite.mockService.On("CreateUserFromGoogle", mock.Anything, "test-google@example.com", "Google User").Return(user, nil)

	jsonData, _ := json.Marshal(map[string]string{"id_token": "test-id-token"})
	req, _ := http.NewRequest("POST", "/auth/google/mobile", bytes.NewBuffer(jsonData))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	suite.router.ServeHTTP(w, req)

	assert.Equal(suite.T(), http.StatusOK, w.Code)

	var resp LoginResponse
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), "test-google@example.com", resp.User.Email)
	assert.NotEmpty(suite.T(), resp.Token)
	assert.NotEmpty(suite.T(), resp.RefreshToken)
}

func (suite *HandlersTestSuite) TestGoogleMobileAuthHandler_InvalidAudience() {
	mockGoogleServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"aud": "malicious-other-app-client-id",
			"email": "attacker@example.com",
			"email_verified": "true",
			"name": "Attacker"
		}`))
	}))
	defer mockGoogleServer.Close()

	oldURL := googleTokenInfoURL
	googleTokenInfoURL = mockGoogleServer.URL
	defer func() { googleTokenInfoURL = oldURL }()

	jsonData, _ := json.Marshal(map[string]string{"id_token": "foreign-id-token"})
	req, _ := http.NewRequest("POST", "/auth/google/mobile", bytes.NewBuffer(jsonData))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	suite.router.ServeHTTP(w, req)

	assert.Equal(suite.T(), http.StatusUnauthorized, w.Code)
}

func (suite *HandlersTestSuite) TestGoogleMobileAuthHandler_InvalidToken() {
	mockGoogleServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error": "invalid_token"}`))
	}))
	defer mockGoogleServer.Close()

	oldURL := googleTokenInfoURL
	googleTokenInfoURL = mockGoogleServer.URL
	defer func() { googleTokenInfoURL = oldURL }()

	jsonData, _ := json.Marshal(map[string]string{"id_token": "invalid-token"})
	req, _ := http.NewRequest("POST", "/auth/google/mobile", bytes.NewBuffer(jsonData))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	suite.router.ServeHTTP(w, req)

	assert.Equal(suite.T(), http.StatusUnauthorized, w.Code)
}

func (suite *HandlersTestSuite) TestVerifyAuthHandler_Success() {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request, _ = http.NewRequest("GET", "/auth/verify", nil)
	c.Set("user", domain.User{
		ID:    42,
		Email: "verify@example.com",
		Name:  "Verify User",
		Role:  "operator",
	})

	suite.handler.VerifyAuthHandler(c)

	assert.Equal(suite.T(), http.StatusOK, w.Code)
	assert.Equal(suite.T(), "42", w.Header().Get("X-User-ID"))
	assert.Equal(suite.T(), "verify@example.com", w.Header().Get("X-User-Email"))
	assert.Equal(suite.T(), "Verify User", w.Header().Get("X-User-Name"))
	assert.Equal(suite.T(), "operator", w.Header().Get("X-User-Role"))
}

func (suite *HandlersTestSuite) TestVerifyAuthHandler_Unauthorized() {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request, _ = http.NewRequest("GET", "/auth/verify", nil)

	suite.handler.VerifyAuthHandler(c)

	assert.Equal(suite.T(), http.StatusUnauthorized, w.Code)
}

func TestHandlersTestSuite(t *testing.T) {
	suite.Run(t, new(HandlersTestSuite))
}
