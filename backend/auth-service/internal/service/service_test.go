package service

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"
	"golang.org/x/crypto/bcrypt"

	"auth-service/internal/domain"
	"auth-service/internal/repository"
)

type ServiceTestSuite struct {
	suite.Suite
	mockUserRepo     *repository.MockUserRepository
	mockActivityRepo *repository.MockActivityLogRepository
	service          AuthService
}

func (suite *ServiceTestSuite) SetupTest() {
	suite.mockUserRepo = new(repository.MockUserRepository)
	suite.mockActivityRepo = new(repository.MockActivityLogRepository)
	suite.service = NewAuthService(suite.mockUserRepo, suite.mockActivityRepo, nil, nil, nil)
}

func (suite *ServiceTestSuite) TearDownTest() {
	suite.mockUserRepo.AssertExpectations(suite.T())
	suite.mockActivityRepo.AssertExpectations(suite.T())
}

func testPasswordHash(password string) string {
	hashed, _ := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hashed)
}

// ─── AuthenticateUser ───────────────────────────────────────────────────────

func (suite *ServiceTestSuite) TestAuthenticateUser_Success() {
	password := "correct_password"
	hashed := testPasswordHash(password)

	user := &domain.User{
		ID:       1,
		Email:    "test@example.com",
		Name:     "Test User",
		Provider: "local",
		Role:     "operator",
		Password: hashed,
	}

	suite.mockUserRepo.On("FindByEmailOrName", mock.Anything, "test@example.com").Return(user, nil)

	result, err := suite.service.AuthenticateUser(context.Background(), "test@example.com", password)
	assert.NoError(suite.T(), err)
	assert.NotNil(suite.T(), result)
	assert.Equal(suite.T(), int64(1), result.ID)
}

func (suite *ServiceTestSuite) TestAuthenticateUser_WrongPassword() {
	hashed := testPasswordHash("correct_password")

	user := &domain.User{
		ID:       1,
		Email:    "test@example.com",
		Provider: "local",
		Password: hashed,
	}

	suite.mockUserRepo.On("FindByEmailOrName", mock.Anything, "test@example.com").Return(user, nil)

	_, err := suite.service.AuthenticateUser(context.Background(), "test@example.com", "wrong_password")
	assert.Error(suite.T(), err)
	assert.ErrorIs(suite.T(), err, domain.ErrUnauthorized)
	assert.Contains(suite.T(), err.Error(), "неверные учетные данные")
}

func (suite *ServiceTestSuite) TestAuthenticateUser_NonLocal() {
	user := &domain.User{
		ID:       1,
		Email:    "test@gmail.com",
		Provider: "google",
		Password: "",
	}

	suite.mockUserRepo.On("FindByEmailOrName", mock.Anything, "test@gmail.com").Return(user, nil)

	_, err := suite.service.AuthenticateUser(context.Background(), "test@gmail.com", "anything")
	assert.Error(suite.T(), err)
	assert.ErrorIs(suite.T(), err, domain.ErrUnauthorized)
	assert.Contains(suite.T(), err.Error(), "неверные учетные данные")
}

func (suite *ServiceTestSuite) TestAuthenticateUser_NotFound() {
	suite.mockUserRepo.On("FindByEmailOrName", mock.Anything, "nonexistent@example.com").Return(nil, assert.AnError)

	_, err := suite.service.AuthenticateUser(context.Background(), "nonexistent@example.com", "password")
	assert.Error(suite.T(), err)
	assert.ErrorIs(suite.T(), err, domain.ErrUnauthorized)
	assert.Contains(suite.T(), err.Error(), "неверные учетные данные")
}

// ─── CreateUserFromGoogle ───────────────────────────────────────────────────

func (suite *ServiceTestSuite) TestCreateUserFromGoogle_NewUser() {
	suite.mockUserRepo.On("FindByEmail", mock.Anything, "new@gmail.com").Return(nil, pgx.ErrNoRows)
	suite.mockUserRepo.On("ExistsByUsername", mock.Anything, "new").Return(false, nil)

	expected := &domain.User{
		ID:       2,
		Email:    "new@gmail.com",
		Name:     "New User",
		Provider: "google",
		Role:     "operator",
	}

	call := suite.mockUserRepo.On("Create", mock.Anything, mock.MatchedBy(func(u *domain.User) bool {
		return u.Email == "new@gmail.com" && u.Provider == "google" && u.Role == "operator"
	})).Return(expected, nil).Run(func(args mock.Arguments) {
		user := args.Get(1).(*domain.User)
		user.ID = 2
	})

	result, err := suite.service.CreateUserFromGoogle(context.Background(), "new@gmail.com", "New User")
	assert.NoError(suite.T(), err)
	assert.NotNil(suite.T(), result)
	assert.Equal(suite.T(), int64(2), result.ID)
	assert.Equal(suite.T(), "google", result.Provider)
	suite.mockUserRepo.AssertCalled(suite.T(), "Create", mock.Anything, mock.AnythingOfType("*domain.User"))
	_ = call
}

func (suite *ServiceTestSuite) TestCreateUserFromGoogle_Existing() {
	existing := &domain.User{
		ID:       1,
		Email:    "existing@gmail.com",
		Name:     "Existing",
		Provider: "google",
		Role:     "operator",
	}

	suite.mockUserRepo.On("FindByEmail", mock.Anything, "existing@gmail.com").Return(existing, nil)

	result, err := suite.service.CreateUserFromGoogle(context.Background(), "existing@gmail.com", "Existing")
	assert.NoError(suite.T(), err)
	assert.NotNil(suite.T(), result)
	assert.Equal(suite.T(), int64(1), result.ID)
	suite.mockUserRepo.AssertNotCalled(suite.T(), "Create", mock.Anything, mock.Anything)
}

func (suite *ServiceTestSuite) TestCreateUserFromGoogle_DBErrorDoesNotCreate() {
	suite.mockUserRepo.On("FindByEmail", mock.Anything, "user@gmail.com").Return(nil, assert.AnError)

	result, err := suite.service.CreateUserFromGoogle(context.Background(), "user@gmail.com", "User")
	assert.Error(suite.T(), err)
	assert.Nil(suite.T(), result)
	suite.mockUserRepo.AssertNotCalled(suite.T(), "Create", mock.Anything, mock.Anything)
}

// ─── CreateUser ─────────────────────────────────────────────────────────────

func (suite *ServiceTestSuite) TestCreateUser_Success() {
	suite.mockUserRepo.On("ExistsByUsername", mock.Anything, "new").Return(false, nil)
	suite.mockUserRepo.On("ExistsByEmailOrName", mock.Anything, "new@example.com", "").Return(false, nil)

	expected := &domain.User{
		ID:       3,
		Username: "new",
		Email:    "new@example.com",
		Name:     "New User",
		Provider: "local",
		Role:     "operator",
		Password: "",
	}

	suite.mockUserRepo.On("Create", mock.Anything, mock.MatchedBy(func(u *domain.User) bool {
		return u.Email == "new@example.com" && u.Username == "new" && u.Provider == "local"
	})).Return(expected, nil).Run(func(args mock.Arguments) {
		user := args.Get(1).(*domain.User)
		user.ID = 3
	})

	req := domain.CreateUserInput{
		Email:    "new@example.com",
		Name:     "New User",
		Password: "password123",
		Role:     "operator",
	}

	result, err := suite.service.CreateUser(context.Background(), req)
	assert.NoError(suite.T(), err)
	assert.NotNil(suite.T(), result)
	assert.Equal(suite.T(), int64(3), result.ID)
	assert.Equal(suite.T(), "new", result.Username)
	assert.Equal(suite.T(), "", result.Password)
}

func (suite *ServiceTestSuite) TestCreateUser_InvalidRoleAndShortPassword() {
	_, err := suite.service.CreateUser(context.Background(), domain.CreateUserInput{
		Email:    "badrole@example.com",
		Password: "password123",
		Role:     "superroot",
	})
	assert.ErrorIs(suite.T(), err, domain.ErrValidation)

	_, err = suite.service.CreateUser(context.Background(), domain.CreateUserInput{
		Email:    "shortpass@example.com",
		Password: "123",
		Role:     "operator",
	})
	assert.ErrorIs(suite.T(), err, domain.ErrValidation)
}

func (suite *ServiceTestSuite) TestCreateUser_Duplicate() {
	suite.mockUserRepo.On("ExistsByUsername", mock.Anything, "exists").Return(true, nil)

	req := domain.CreateUserInput{
		Email:    "exists@example.com",
		Name:     "Exists",
		Password: "password",
		Role:     "operator",
	}

	result, err := suite.service.CreateUser(context.Background(), req)
	assert.Error(suite.T(), err)
	assert.ErrorIs(suite.T(), err, domain.ErrConflict)
	assert.Nil(suite.T(), result)
	assert.Contains(suite.T(), err.Error(), "уже существует")
}

// ─── UpdateUser ─────────────────────────────────────────────────────────────

func (suite *ServiceTestSuite) TestUpdateUser_Success() {
	existing := &domain.User{ID: 1, Email: "old@example.com", Name: "Old Name", Role: "operator"}

	updated := &domain.User{ID: 1, Email: "new@example.com", Name: "New Name", Role: "admin"}

	suite.mockUserRepo.On("FindByID", mock.Anything, int64(1)).Return(existing, nil)
	suite.mockUserRepo.On("ExistsByEmailOrName", mock.Anything, "new@example.com", "").Return(false, nil)

	updateParams := domain.UpdateUserParams{
		Name:  "New Name",
		Email: "new@example.com",
		Role:  "admin",
	}
	suite.mockUserRepo.On("Update", mock.Anything, int64(1), updateParams).Return(updated, nil)

	req := domain.UpdateUserInput{
		Name:  "New Name",
		Email: "new@example.com",
		Role:  "admin",
	}

	result, err := suite.service.UpdateUser(context.Background(), 1, req)
	assert.NoError(suite.T(), err)
	assert.NotNil(suite.T(), result)
	assert.Equal(suite.T(), "New Name", result.Name)
	assert.Equal(suite.T(), "", result.Password)
}

func (suite *ServiceTestSuite) TestUpdateUser_LastAdminDemotionBlocked() {
	existing := &domain.User{ID: 1, Email: "admin@example.com", Role: "admin"}
	suite.mockUserRepo.On("FindByID", mock.Anything, int64(1)).Return(existing, nil)
	suite.mockUserRepo.On("CountByRole", mock.Anything, "admin").Return(1, nil)

	result, err := suite.service.UpdateUser(context.Background(), 1, domain.UpdateUserInput{Role: "operator"})
	assert.ErrorIs(suite.T(), err, domain.ErrValidation)
	assert.Nil(suite.T(), result)
}

func (suite *ServiceTestSuite) TestUpdateUser_InvalidRole() {
	existing := &domain.User{ID: 1, Email: "user@example.com", Role: "operator"}
	suite.mockUserRepo.On("FindByID", mock.Anything, int64(1)).Return(existing, nil)

	result, err := suite.service.UpdateUser(context.Background(), 1, domain.UpdateUserInput{Role: "hacker"})
	assert.ErrorIs(suite.T(), err, domain.ErrValidation)
	assert.Nil(suite.T(), result)
}

func (suite *ServiceTestSuite) TestUpdateUser_DelegatesRenamedOutboxToRepo() {
	existing := &domain.User{ID: 5, Email: "seller@example.com", Name: "Old Seller", Role: "operator"}
	updated := &domain.User{ID: 5, Email: "seller@example.com", Name: "Renamed Seller", Role: "operator"}

	suite.mockUserRepo.On("FindByID", mock.Anything, int64(5)).Return(existing, nil)
	suite.mockUserRepo.On("Update", mock.Anything, int64(5), domain.UpdateUserParams{Name: "Renamed Seller"}).Return(updated, nil)

	result, err := suite.service.UpdateUser(context.Background(), 5, domain.UpdateUserInput{Name: "Renamed Seller"})
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), "Renamed Seller", result.Name)
}

func (suite *ServiceTestSuite) TestUpdateUser_NotFound() {
	suite.mockUserRepo.On("FindByID", mock.Anything, int64(999)).Return(nil, assert.AnError)

	req := domain.UpdateUserInput{Name: "Test"}
	result, err := suite.service.UpdateUser(context.Background(), 999, req)
	assert.Error(suite.T(), err)
	assert.ErrorIs(suite.T(), err, domain.ErrNotFound)
	assert.Nil(suite.T(), result)
	assert.Contains(suite.T(), err.Error(), "не найден")
}

func (suite *ServiceTestSuite) TestUpdateUser_DuplicateEmail() {
	existing := &domain.User{ID: 1, Email: "old@example.com", Name: "Old"}
	suite.mockUserRepo.On("FindByID", mock.Anything, int64(1)).Return(existing, nil)
	suite.mockUserRepo.On("ExistsByEmailOrName", mock.Anything, "taken@example.com", "").Return(true, nil)

	req := domain.UpdateUserInput{Email: "taken@example.com"}
	result, err := suite.service.UpdateUser(context.Background(), 1, req)
	assert.Error(suite.T(), err)
	assert.ErrorIs(suite.T(), err, domain.ErrConflict)
	assert.Nil(suite.T(), result)
	assert.Contains(suite.T(), err.Error(), "уже существует")
}

func (suite *ServiceTestSuite) TestUpdateUser_NoFields() {
	existing := &domain.User{ID: 1, Email: "test@example.com"}
	suite.mockUserRepo.On("FindByID", mock.Anything, int64(1)).Return(existing, nil)

	req := domain.UpdateUserInput{}
	result, err := suite.service.UpdateUser(context.Background(), 1, req)
	assert.Error(suite.T(), err)
	assert.ErrorIs(suite.T(), err, domain.ErrValidation)
	assert.Nil(suite.T(), result)
	assert.Contains(suite.T(), err.Error(), "нет полей для обновления")
}

// ─── DeleteUser ─────────────────────────────────────────────────────────────

func (suite *ServiceTestSuite) TestDeleteUser_Success() {
	existing := &domain.User{ID: 1, Email: "test@example.com", Role: "operator"}
	suite.mockUserRepo.On("FindByID", mock.Anything, int64(1)).Return(existing, nil)
	suite.mockUserRepo.On("Delete", mock.Anything, int64(1)).Return(nil)

	err := suite.service.DeleteUser(context.Background(), 1)
	assert.NoError(suite.T(), err)
}

func (suite *ServiceTestSuite) TestDeleteUser_SelfDeleteAndLastAdminBlocked() {
	ctx := domain.WithActorUserID(context.Background(), 5)
	err := suite.service.DeleteUser(ctx, 5)
	assert.ErrorIs(suite.T(), err, domain.ErrValidation)

	admin := &domain.User{ID: 2, Email: "admin@example.com", Role: "admin"}
	suite.mockUserRepo.On("FindByID", mock.Anything, int64(2)).Return(admin, nil)
	suite.mockUserRepo.On("CountByRole", mock.Anything, "admin").Return(1, nil)
	err = suite.service.DeleteUser(context.Background(), 2)
	assert.ErrorIs(suite.T(), err, domain.ErrValidation)
}

func (suite *ServiceTestSuite) TestDeleteUser_NotFound() {
	suite.mockUserRepo.On("FindByID", mock.Anything, int64(999)).Return(nil, assert.AnError)

	err := suite.service.DeleteUser(context.Background(), 999)
	assert.Error(suite.T(), err)
	assert.ErrorIs(suite.T(), err, domain.ErrNotFound)
	assert.Contains(suite.T(), err.Error(), "не найден")
}

// ─── GetUsers ───────────────────────────────────────────────────────────────

func (suite *ServiceTestSuite) TestGetUsers() {
	users := []domain.User{
		{ID: 1, Email: "user1@example.com", Name: "User 1", Password: "secret1"},
		{ID: 2, Email: "user2@example.com", Name: "User 2", Password: "secret2"},
	}
	suite.mockUserRepo.On("FindAll", mock.Anything).Return(users, nil)

	result, err := suite.service.GetUsers(context.Background())
	assert.NoError(suite.T(), err)
	assert.Len(suite.T(), result, 2)
	assert.Equal(suite.T(), "", result[0].Password)
	assert.Equal(suite.T(), "", result[1].Password)
}

func (suite *ServiceTestSuite) TestGetUsers_Empty() {
	suite.mockUserRepo.On("FindAll", mock.Anything).Return([]domain.User{}, nil)

	result, err := suite.service.GetUsers(context.Background())
	assert.NoError(suite.T(), err)
	assert.Empty(suite.T(), result)
}

// ─── GetCurrentUser ─────────────────────────────────────────────────────────

func (suite *ServiceTestSuite) TestGetCurrentUser_Success() {
	user := &domain.User{ID: 1, Email: "test@example.com", Password: "secret"}
	suite.mockUserRepo.On("FindByID", mock.Anything, int64(1)).Return(user, nil)

	result, err := suite.service.GetCurrentUser(context.Background(), 1)
	assert.NoError(suite.T(), err)
	assert.NotNil(suite.T(), result)
	assert.Equal(suite.T(), "", result.Password)
}

func (suite *ServiceTestSuite) TestGetCurrentUser_NotFound() {
	suite.mockUserRepo.On("FindByID", mock.Anything, int64(999)).Return(nil, assert.AnError)

	result, err := suite.service.GetCurrentUser(context.Background(), 999)
	assert.Error(suite.T(), err)
	assert.ErrorIs(suite.T(), err, domain.ErrNotFound)
	assert.Nil(suite.T(), result)
}

// ─── GetTotalUsersCount ─────────────────────────────────────────────────────

func (suite *ServiceTestSuite) TestGetTotalUsersCount() {
	suite.mockUserRepo.On("CountAll", mock.Anything).Return(10, nil)

	count, err := suite.service.GetTotalUsersCount(context.Background())
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), 10, count)
}

// ─── LogUserActivity ────────────────────────────────────────────────────────

func (suite *ServiceTestSuite) TestLogUserActivity() {
	user := &domain.User{ID: 1, Name: "Test", Email: "test@example.com"}

	suite.mockActivityRepo.On("Create", mock.Anything, mock.MatchedBy(func(log *domain.UserActivityLog) bool {
		return log.UserID == 1 && log.Action == "login" && log.ResourceType == "user"
	})).Return(&domain.UserActivityLog{ID: 1, UserID: 1, Action: "login"}, nil)

	err := suite.service.LogUserActivity(context.Background(), user, "login", "user", nil, "details", "127.0.0.1", "Mozilla")
	assert.NoError(suite.T(), err)
}

func (suite *ServiceTestSuite) TestLogUserActivity_WithResourceID() {
	user := &domain.User{ID: 2, Name: "Admin", Email: "admin@example.com"}
	resourceID := int64(42)

	suite.mockActivityRepo.On("Create", mock.Anything, mock.MatchedBy(func(log *domain.UserActivityLog) bool {
		return log.ResourceID != nil && *log.ResourceID == 42
	})).Return(&domain.UserActivityLog{ID: 2, UserID: 2, Action: "update_part"}, nil)

	err := suite.service.LogUserActivity(context.Background(), user, "update_part", "part", &resourceID, "Updated", "10.0.0.1", "curl")
	assert.NoError(suite.T(), err)
}

// ─── GetUserActivityLogs ────────────────────────────────────────────────────

func (suite *ServiceTestSuite) TestGetUserActivityLogs() {
	now := time.Now()
	userID := int64(1)
	filters := domain.ActivityLogFilters{
		UserID: &userID,
		Action: "login",
		Limit:  50,
	}

	repoFilters := domain.ActivityLogFilters{
		UserID: &userID,
		Action: "login",
		Limit:  51,
	}

	expected := []domain.UserActivityLog{
		{ID: 1, UserID: 1, Action: "login", CreatedAt: now},
	}

	suite.mockActivityRepo.On("FindWithFilters", mock.Anything, repoFilters).Return(expected, nil)

	result, err := suite.service.GetUserActivityLogs(context.Background(), filters)
	assert.NoError(suite.T(), err)
	assert.Len(suite.T(), result.Logs, 1)
	assert.False(suite.T(), result.HasMore)
	assert.Empty(suite.T(), result.NextCursor)
	assert.Equal(suite.T(), "login", result.Logs[0].Action)
}

func (suite *ServiceTestSuite) TestGetUserActivityLogs_CursorPaginationAndInvalidCursor() {
	now := time.Now().UTC()
	filters := domain.ActivityLogFilters{Limit: 1}
	repoFilters := domain.ActivityLogFilters{Limit: 2}

	suite.mockActivityRepo.On("FindWithFilters", mock.Anything, repoFilters).Return([]domain.UserActivityLog{
		{ID: 20, Action: "login", CreatedAt: now},
		{ID: 19, Action: "logout", CreatedAt: now.Add(-time.Minute)},
	}, nil).Once()

	page, err := suite.service.GetUserActivityLogs(context.Background(), filters)
	assert.NoError(suite.T(), err)
	assert.True(suite.T(), page.HasMore)
	assert.NotEmpty(suite.T(), page.NextCursor)
	assert.Len(suite.T(), page.Logs, 1)
	assert.Equal(suite.T(), int64(20), page.Logs[0].ID)

	// Second page with valid nextCursor
	suite.mockActivityRepo.On("FindWithFilters", mock.Anything, mock.MatchedBy(func(f domain.ActivityLogFilters) bool {
		return f.CursorID == 20 && f.CursorCreatedAt != nil && f.Limit == 2
	})).Return([]domain.UserActivityLog{
		{ID: 19, Action: "logout", CreatedAt: now.Add(-time.Minute)},
	}, nil).Once()

	nextPage, err := suite.service.GetUserActivityLogs(context.Background(), domain.ActivityLogFilters{
		Limit:  1,
		Cursor: page.NextCursor,
	})
	assert.NoError(suite.T(), err)
	assert.False(suite.T(), nextPage.HasMore)
	assert.Empty(suite.T(), nextPage.NextCursor)
	assert.Len(suite.T(), nextPage.Logs, 1)
	assert.Equal(suite.T(), int64(19), nextPage.Logs[0].ID)

	// Invalid cursor fails validation
	_, err = suite.service.GetUserActivityLogs(context.Background(), domain.ActivityLogFilters{
		Limit:  10,
		Cursor: "not-a-valid-cursor",
	})
	assert.ErrorIs(suite.T(), err, domain.ErrValidation)
}

// ─── Logout ─────────────────────────────────────────────────────────────────

func (suite *ServiceTestSuite) TestLogout() {
	suite.mockUserRepo.On("IncrementTokenVersion", mock.Anything, int64(1)).Return(nil)
	err := suite.service.Logout(context.Background(), 1)
	assert.NoError(suite.T(), err)
}

// ─── Self-Service Profile & Password ────────────────────────────────────────

func (suite *ServiceTestSuite) TestUpdateProfile_Success() {
	existingUser := &domain.User{
		ID:       10,
		Username: "olduser",
		Name:     "Old Name",
	}
	suite.mockUserRepo.On("FindByID", mock.Anything, int64(10)).Return(existingUser, nil)
	suite.mockUserRepo.On("ExistsByUsername", mock.Anything, "newuser").Return(false, nil)

	updatedUser := &domain.User{
		ID:       10,
		Username: "newuser",
		Name:     "New Name",
		INN:      "1234567890",
	}
	suite.mockUserRepo.On("UpdateProfile", mock.Anything, int64(10), "New Name", "newuser", "1234567890").Return(updatedUser, nil)

	req := domain.UpdateProfileInput{
		Name:     "New Name",
		Username: "newuser",
		INN:      "1234567890",
	}
	res, err := suite.service.UpdateProfile(context.Background(), 10, req)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), "New Name", res.Name)
	assert.Equal(suite.T(), "newuser", res.Username)
}

func (suite *ServiceTestSuite) TestChangePassword_Success() {
	hashed := testPasswordHash("current_password123")
	user := &domain.User{
		ID:       10,
		Provider: "local",
		Password: hashed,
	}
	suite.mockUserRepo.On("FindByID", mock.Anything, int64(10)).Return(user, nil)
	suite.mockUserRepo.On("UpdatePassword", mock.Anything, int64(10), mock.AnythingOfType("string")).Return(nil)
	suite.mockActivityRepo.On("Create", mock.Anything, mock.Anything).Return(&domain.UserActivityLog{ID: 1}, nil)

	err := suite.service.ChangePassword(context.Background(), 10, "current_password123", "new_secure_password123")
	assert.NoError(suite.T(), err)
}

func (suite *ServiceTestSuite) TestChangePassword_WrongOldPassword() {
	hashed := testPasswordHash("current_password123")
	user := &domain.User{
		ID:       10,
		Provider: "local",
		Password: hashed,
	}
	suite.mockUserRepo.On("FindByID", mock.Anything, int64(10)).Return(user, nil)

	err := suite.service.ChangePassword(context.Background(), 10, "wrong_password", "new_secure_password123")
	assert.Error(suite.T(), err)
	assert.ErrorIs(suite.T(), err, domain.ErrValidation)
	assert.Contains(suite.T(), err.Error(), "неверный текущий пароль")
}

func (suite *ServiceTestSuite) TestChangePassword_GoogleProviderBlocked() {
	user := &domain.User{
		ID:       10,
		Provider: "google",
	}
	suite.mockUserRepo.On("FindByID", mock.Anything, int64(10)).Return(user, nil)

	err := suite.service.ChangePassword(context.Background(), 10, "anything", "new_secure_password123")
	assert.Error(suite.T(), err)
	assert.ErrorIs(suite.T(), err, domain.ErrValidation)
	assert.Contains(suite.T(), err.Error(), "смена пароля недоступна для учетных записей через google")
}

func (suite *ServiceTestSuite) TestUpdateAvatar() {
	user := &domain.User{
		ID: 10,
	}
	suite.mockUserRepo.On("FindByID", mock.Anything, int64(10)).Return(user, nil)
	suite.mockUserRepo.On("UpdateAvatar", mock.Anything, int64(10), "/auth/avatars/avatar_10.jpg").Return(&domain.User{ID: 10, AvatarURL: "/auth/avatars/avatar_10.jpg"}, nil)
	suite.mockActivityRepo.On("Create", mock.Anything, mock.Anything).Return(&domain.UserActivityLog{ID: 2}, nil)

	res, err := suite.service.UpdateAvatar(context.Background(), 10, "/auth/avatars/avatar_10.jpg")
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), "/auth/avatars/avatar_10.jpg", res.AvatarURL)
}

func (suite *ServiceTestSuite) TestDeleteAvatar() {
	user := &domain.User{
		ID:        10,
		AvatarURL: "/auth/avatars/avatar_10.jpg",
	}
	suite.mockUserRepo.On("FindByID", mock.Anything, int64(10)).Return(user, nil)
	suite.mockUserRepo.On("UpdateAvatar", mock.Anything, int64(10), "").Return(&domain.User{ID: 10, AvatarURL: ""}, nil)
	suite.mockActivityRepo.On("Create", mock.Anything, mock.Anything).Return(&domain.UserActivityLog{ID: 3}, nil)

	res, err := suite.service.DeleteAvatar(context.Background(), 10)
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), "", res.AvatarURL)
}

func TestServiceTestSuite(t *testing.T) {
	suite.Run(t, new(ServiceTestSuite))
}
