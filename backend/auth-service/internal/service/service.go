package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"auth-service/internal/domain"
	"auth-service/internal/repository"
	"auth-service/internal/security"
	"avtoplaneta/pkg/constants"
	"avtoplaneta/pkg/cursor"
	"avtoplaneta/pkg/logger"
)

const minPasswordLength = 8

// AuthService определяет интерфейс бизнес-логики аутентификации и пользователей
type AuthService interface {
	AuthenticateUser(ctx context.Context, email, password string) (*domain.User, error)
	CreateUserFromGoogle(ctx context.Context, email, name string) (*domain.User, error)
	GetCurrentUser(ctx context.Context, userID int64) (*domain.User, error)
	Logout(ctx context.Context, userID int64) error

	CreateUser(ctx context.Context, req domain.CreateUserInput) (*domain.User, error)
	GetUsers(ctx context.Context) ([]domain.User, error)
	UpdateUser(ctx context.Context, userID int64, req domain.UpdateUserInput) (*domain.User, error)
	DeleteUser(ctx context.Context, userID int64) error
	GetTotalUsersCount(ctx context.Context) (int, error)

	UpdateProfile(ctx context.Context, userID int64, req domain.UpdateProfileInput) (*domain.User, error)
	ChangePassword(ctx context.Context, userID int64, oldPassword, newPassword string) error
	UpdateAvatar(ctx context.Context, userID int64, avatarURL string) (*domain.User, error)
	DeleteAvatar(ctx context.Context, userID int64) (*domain.User, error)

	LogUserActivity(ctx context.Context, user *domain.User, action, resourceType string, resourceID *int64, details, ip, userAgent string) error
	GetUserActivityLogs(ctx context.Context, filters domain.ActivityLogFilters) (domain.ActivityLogPage, error)

	GenerateCSRFToken(ctx context.Context, userID *int64) (string, error)
}

type authService struct {
	userRepo     repository.UserRepository
	activityRepo repository.ActivityLogRepository
	sessionStore security.SessionStore
	rateLimiter  security.RateLimiter
	csrfManager  security.CSRFManager
}

// NewAuthService создает новый экземпляр AuthService с dependency injection
func NewAuthService(
	userRepo repository.UserRepository,
	activityRepo repository.ActivityLogRepository,
	sessionStore security.SessionStore,
	rateLimiter security.RateLimiter,
	csrfManager security.CSRFManager,
) AuthService {
	return &authService{
		userRepo:     userRepo,
		activityRepo: activityRepo,
		sessionStore: sessionStore,
		rateLimiter:  rateLimiter,
		csrfManager:  csrfManager,
	}
}

func (s *authService) AuthenticateUser(ctx context.Context, email, password string) (*domain.User, error) {
	trimmedIdentifier := strings.TrimSpace(email)
	if trimmedIdentifier == "" {
		return nil, domain.NewDomainError(domain.ErrValidation, "логин не может быть пустым")
	}

	if s.rateLimiter != nil {
		if limited, _ := s.rateLimiter.IsLimited(strings.ToLower(trimmedIdentifier)+":user", 10, time.Minute); limited {
			slog.WarnContext(ctx, "Rate limit exceeded for user login", slog.String("identifier", trimmedIdentifier))
			return nil, domain.NewDomainError(domain.ErrRateLimited, "слишком много попыток входа")
		}
	}

	user, err := s.userRepo.FindByEmailOrName(ctx, trimmedIdentifier)
	if err != nil {
		slog.WarnContext(ctx, "User not found during login", slog.String("identifier", trimmedIdentifier))
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
		return nil, domain.NewDomainError(domain.ErrUnauthorized, "неверные учетные данные")
	}

	if user.Provider != "local" || user.Password == "" {
		slog.WarnContext(ctx, "Attempt to login with non-local user", slog.String("identifier", trimmedIdentifier))
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
		return nil, domain.NewDomainError(domain.ErrUnauthorized, "неверные учетные данные")
	}

	if err := security.CheckPassword(user.Password, password); err != nil {
		slog.WarnContext(ctx, "Invalid password during login", slog.String("identifier", trimmedIdentifier))
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
		return nil, domain.NewDomainError(domain.ErrUnauthorized, "неверные учетные данные")
	}

	slog.InfoContext(ctx, "User authenticated successfully", slog.String("email", user.Email), slog.String("name", user.Name))

	return user, nil
}

func (s *authService) CreateUserFromGoogle(ctx context.Context, email, name string) (*domain.User, error) {
	cleanEmail := strings.ToLower(strings.TrimSpace(email))
	if cleanEmail == "" || !strings.Contains(cleanEmail, "@") {
		return nil, domain.NewDomainError(domain.ErrValidation, "некорректный email Google аккаунта")
	}

	existing, err := s.userRepo.FindByEmail(ctx, cleanEmail)
	if err == nil && existing != nil {
		slog.InfoContext(ctx, "Existing Google user found", slog.String("email", cleanEmail))
		return existing, nil
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("ошибка поиска пользователя по email %q: %w", cleanEmail, err)
	}

	baseUsername := strings.Split(cleanEmail, "@")[0]
	username := baseUsername
	if username != "" {
		if exists, err := s.userRepo.ExistsByUsername(ctx, username); err == nil && exists {
			username = fmt.Sprintf("%s_%d", baseUsername, time.Now().Unix()%100000)
		}
	}

	user := &domain.User{
		Username: username,
		Email:    cleanEmail,
		Name:     strings.TrimSpace(name),
		Provider: "google",
		Role:     constants.RoleOperator,
	}

	if _, err := s.userRepo.Create(ctx, user); err != nil {
		slog.ErrorContext(ctx, "Failed to create Google user", logger.Err(err), slog.String("email", cleanEmail))
		return nil, err
	}

	slog.InfoContext(ctx, "New Google user created", slog.String("email", cleanEmail))
	return user, nil
}

func (s *authService) GetCurrentUser(ctx context.Context, userID int64) (*domain.User, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to get current user", logger.Err(err), slog.Int64("user_id", userID))
		return nil, domain.NewDomainError(domain.ErrNotFound, "пользователь не найден")
	}

	user.Password = ""
	return user, nil
}

func (s *authService) Logout(ctx context.Context, userID int64) error {
	if userID > 0 {
		if err := s.userRepo.IncrementTokenVersion(ctx, userID); err != nil && !errors.Is(err, pgx.ErrNoRows) && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("не удалось отозвать токены пользователя %d: %w", userID, err)
		}
	}

	if s.csrfManager != nil {
		s.csrfManager.Invalidate(userID)
	}

	slog.InfoContext(ctx, "User logged out", slog.Int64("user_id", userID))
	return nil
}

func (s *authService) CreateUser(ctx context.Context, req domain.CreateUserInput) (*domain.User, error) {
	req.Username = strings.ToLower(strings.TrimSpace(req.Username))
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	req.Role = strings.ToLower(strings.TrimSpace(req.Role))

	// Если username не передан, но передан email, генерируем username из email
	if req.Username == "" && req.Email != "" {
		req.Username = strings.Split(req.Email, "@")[0]
	}

	if req.Username == "" && req.Email == "" {
		return nil, domain.NewDomainError(domain.ErrValidation, "необходимо указать логин или email")
	}

	if !constants.IsValidRole(req.Role) {
		return nil, domain.NewDomainError(domain.ErrValidation, "недопустимая роль пользователя (допустимы: admin, manager, operator)")
	}

	if len(strings.TrimSpace(req.Password)) < minPasswordLength {
		return nil, domain.NewDomainError(domain.ErrValidation, "пароль должен содержать минимум 8 символов")
	}

	if req.Username != "" {
		exists, err := s.userRepo.ExistsByUsername(ctx, req.Username)
		if err != nil {
			return nil, err
		}
		if exists {
			return nil, domain.NewDomainError(domain.ErrConflict, "пользователь с таким логином уже существует")
		}
	}

	if req.Email != "" {
		exists, err := s.userRepo.ExistsByEmailOrName(ctx, req.Email, "")
		if err != nil {
			return nil, err
		}
		if exists {
			return nil, domain.NewDomainError(domain.ErrConflict, "пользователь с таким email уже существует")
		}
	}

	hashedPassword, err := security.HashPassword(req.Password)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to hash password", logger.Err(err))
		return nil, err
	}

	user := &domain.User{
		Username:  req.Username,
		Email:     req.Email,
		Name:      req.Name,
		Initials:  req.Initials,
		INN:       req.INN,
		Provider:  "local",
		Role:      req.Role,
		Password:  hashedPassword,
		AvatarURL: req.AvatarURL,
	}

	if _, err := s.userRepo.Create(ctx, user); err != nil {
		slog.ErrorContext(ctx, "Failed to create user", logger.Err(err), slog.String("username", req.Username))
		return nil, err
	}

	user.Password = ""

	slog.InfoContext(ctx, "User created successfully",
		slog.String("username", req.Username),
		slog.String("email", req.Email),
		slog.String("role", req.Role),
	)

	return user, nil
}

func (s *authService) GetUsers(ctx context.Context) ([]domain.User, error) {
	users, err := s.userRepo.FindAll(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to get users", logger.Err(err))
		return nil, err
	}

	for i := range users {
		users[i].Password = ""
	}

	return users, nil
}

func (s *authService) UpdateUser(ctx context.Context, userID int64, req domain.UpdateUserInput) (*domain.User, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, domain.NewDomainError(domain.ErrNotFound, "пользователь не найден")
	}

	req.Username = strings.ToLower(strings.TrimSpace(req.Username))
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	req.Role = strings.ToLower(strings.TrimSpace(req.Role))

	if req.Role != "" && !constants.IsValidRole(req.Role) {
		return nil, domain.NewDomainError(domain.ErrValidation, "недопустимая роль пользователя (допустимы: admin, manager, operator)")
	}

	if user.Role == constants.RoleAdmin && req.Role != "" && req.Role != constants.RoleAdmin {
		adminCount, err := s.userRepo.CountByRole(ctx, constants.RoleAdmin)
		if err != nil {
			return nil, fmt.Errorf("ошибка проверки количества администраторов: %w", err)
		}
		if adminCount <= 1 {
			return nil, domain.NewDomainError(domain.ErrValidation, "нельзя понизить роль последнего администратора")
		}
	}

	if req.Username != "" && req.Username != user.Username {
		exists, err := s.userRepo.ExistsByUsername(ctx, req.Username)
		if err != nil {
			return nil, err
		}
		if exists {
			return nil, domain.NewDomainError(domain.ErrConflict, "пользователь с таким логином уже существует")
		}
	}

	if req.Email != "" && req.Email != user.Email {
		exists, err := s.userRepo.ExistsByEmailOrName(ctx, req.Email, "")
		if err != nil {
			return nil, err
		}
		if exists {
			return nil, domain.NewDomainError(domain.ErrConflict, "пользователь с таким email уже существует")
		}
	}

	var avatarURLPtr *string
	if req.AvatarURL != "" {
		avatarURLPtr = &req.AvatarURL
	}

	updateParams := domain.UpdateUserParams{
		Username:  req.Username,
		Name:      req.Name,
		Email:     req.Email,
		Initials:  req.Initials,
		INN:       req.INN,
		Role:      req.Role,
		AvatarURL: avatarURLPtr,
	}

	if updateParams.Username == "" && updateParams.Name == "" && updateParams.Email == "" &&
		updateParams.Initials == "" && updateParams.INN == "" &&
		updateParams.Role == "" && updateParams.AvatarURL == nil {
		return nil, domain.NewDomainError(domain.ErrValidation, "нет полей для обновления")
	}

	updatedUser, err := s.userRepo.Update(ctx, userID, updateParams)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to update user", logger.Err(err), slog.Int64("user_id", userID))
		return nil, err
	}

	if req.Role != "" && req.Role != user.Role && s.csrfManager != nil {
		s.csrfManager.Invalidate(userID)
	}

	updatedUser.Password = ""

	slog.InfoContext(ctx, "User updated successfully", slog.Int64("user_id", userID))
	return updatedUser, nil
}

func (s *authService) DeleteUser(ctx context.Context, userID int64) error {
	if actorID, ok := domain.ActorUserIDFromContext(ctx); ok && actorID == userID {
		return domain.NewDomainError(domain.ErrValidation, "нельзя удалить собственную учетную запись")
	}

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return domain.NewDomainError(domain.ErrNotFound, "пользователь не найден")
	}

	if user.Role == constants.RoleAdmin {
		adminCount, err := s.userRepo.CountByRole(ctx, constants.RoleAdmin)
		if err != nil {
			return fmt.Errorf("ошибка проверки количества администраторов: %w", err)
		}
		if adminCount <= 1 {
			return domain.NewDomainError(domain.ErrValidation, "нельзя удалить последнего администратора")
		}
	}

	if err := s.userRepo.Delete(ctx, userID); err != nil {
		slog.ErrorContext(ctx, "Failed to delete user", logger.Err(err), slog.Int64("user_id", userID))
		return err
	}

	if s.csrfManager != nil {
		s.csrfManager.Invalidate(userID)
	}

	slog.InfoContext(ctx, "User deleted successfully", slog.Int64("user_id", userID))
	return nil
}

func (s *authService) GetTotalUsersCount(ctx context.Context) (int, error) {
	count, err := s.userRepo.CountAll(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to get users count", logger.Err(err))
		return 0, err
	}
	return count, nil
}

func (s *authService) LogUserActivity(ctx context.Context, user *domain.User, action, resourceType string, resourceID *int64, details, ip, userAgent string) error {
	userIdentifier := user.Email
	if userIdentifier == "" {
		userIdentifier = user.Username
	}
	log := &domain.UserActivityLog{
		UserID:       user.ID,
		UserName:     user.Name,
		UserEmail:    userIdentifier,
		Action:       action,
		ResourceType: resourceType,
		ResourceID:   resourceID,
		Details:      details,
		IPAddress:    ip,
		UserAgent:    userAgent,
	}

	if _, err := s.activityRepo.Create(ctx, log); err != nil {
		slog.ErrorContext(ctx, "Failed to log user activity",
			logger.Err(err),
			slog.Int64("user_id", user.ID),
			slog.String("action", action),
		)
		return err
	}

	return nil
}

func (s *authService) GetUserActivityLogs(ctx context.Context, filters domain.ActivityLogFilters) (domain.ActivityLogPage, error) {
	limit := filters.Limit
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}

	repoFilters := filters
	repoFilters.Limit = limit + 1
	if filters.Cursor != "" {
		cursorTime, cursorID, err := cursor.DecodeTimeID(filters.Cursor)
		if err != nil {
			return domain.ActivityLogPage{}, domain.NewDomainError(domain.ErrValidation, "некорректный курсор пагинации")
		}
		repoFilters.CursorCreatedAt = &cursorTime
		repoFilters.CursorID = cursorID
	}

	logs, err := s.activityRepo.FindWithFilters(ctx, repoFilters)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to get user activity logs", logger.Err(err))
		return domain.ActivityLogPage{}, err
	}

	hasMore := false
	nextCursor := ""
	if len(logs) > limit {
		hasMore = true
		logs = logs[:limit]
		last := logs[limit-1]
		nextCursor = cursor.EncodeTimeID(last.CreatedAt, last.ID)
	}
	if logs == nil {
		logs = []domain.UserActivityLog{}
	}

	return domain.ActivityLogPage{
		Logs:       logs,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}, nil
}

func (s *authService) GenerateCSRFToken(_ context.Context, userID *int64) (string, error) {
	if s.csrfManager != nil {
		return s.csrfManager.GenerateToken(userID)
	}
	return "", nil
}

func (s *authService) UpdateProfile(ctx context.Context, userID int64, req domain.UpdateProfileInput) (*domain.User, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, domain.NewDomainError(domain.ErrNotFound, "пользователь не найден")
	}

	req.Username = strings.ToLower(strings.TrimSpace(req.Username))
	if req.Username != "" && req.Username != user.Username {
		exists, err := s.userRepo.ExistsByUsername(ctx, req.Username)
		if err != nil {
			return nil, err
		}
		if exists {
			return nil, domain.NewDomainError(domain.ErrConflict, "пользователь с таким логином уже существует")
		}
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = user.Name
	}

	updatedUser, err := s.userRepo.UpdateProfile(ctx, userID, name, req.Username, strings.TrimSpace(req.INN))
	if err != nil {
		slog.ErrorContext(ctx, "Failed to update profile", logger.Err(err), slog.Int64("user_id", userID))
		return nil, err
	}

	updatedUser.Password = ""
	return updatedUser, nil
}

func (s *authService) ChangePassword(ctx context.Context, userID int64, oldPassword, newPassword string) error {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return domain.NewDomainError(domain.ErrNotFound, "пользователь не найден")
	}

	if strings.ToLower(strings.TrimSpace(user.Provider)) != "local" {
		return domain.NewDomainError(domain.ErrValidation, fmt.Sprintf("смена пароля недоступна для учетных записей через %s", user.Provider))
	}

	if !security.VerifyPassword(user.Password, oldPassword) {
		return domain.NewDomainError(domain.ErrValidation, "неверный текущий пароль")
	}

	newPassword = strings.TrimSpace(newPassword)
	if len(newPassword) < minPasswordLength {
		return domain.NewDomainError(domain.ErrValidation, "новый пароль должен содержать минимум 8 символов")
	}

	hashed, err := security.HashPassword(newPassword)
	if err != nil {
		return fmt.Errorf("ошибка хеширования пароля: %w", err)
	}

	if err := s.userRepo.UpdatePassword(ctx, userID, hashed); err != nil {
		return fmt.Errorf("ошибка сохранения пароля: %w", err)
	}

	if s.csrfManager != nil {
		s.csrfManager.Invalidate(userID)
	}

	_ = s.LogUserActivity(ctx, user, "change_password", "user", &userID, "Пользователь успешно сменил пароль", "", "")
	return nil
}

func (s *authService) UpdateAvatar(ctx context.Context, userID int64, avatarURL string) (*domain.User, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, domain.NewDomainError(domain.ErrNotFound, "пользователь не найден")
	}

	updatedUser, err := s.userRepo.UpdateAvatar(ctx, userID, strings.TrimSpace(avatarURL))
	if err != nil {
		return nil, fmt.Errorf("ошибка обновления аватара: %w", err)
	}

	updatedUser.Password = ""
	_ = s.LogUserActivity(ctx, user, "update_avatar", "user", &userID, "Пользователь обновил аватарку", "", "")
	return updatedUser, nil
}

func (s *authService) DeleteAvatar(ctx context.Context, userID int64) (*domain.User, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, domain.NewDomainError(domain.ErrNotFound, "пользователь не найден")
	}

	updatedUser, err := s.userRepo.UpdateAvatar(ctx, userID, "")
	if err != nil {
		return nil, fmt.Errorf("ошибка удаления аватара: %w", err)
	}

	updatedUser.Password = ""
	_ = s.LogUserActivity(ctx, user, "delete_avatar", "user", &userID, "Пользователь удалил аватарку", "", "")
	return updatedUser, nil
}
