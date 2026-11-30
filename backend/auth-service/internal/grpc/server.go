package grpc

import (
	"context"
	"errors"
	"log/slog"
	"runtime"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	authv1 "avtoplaneta/gen/auth/v1"
	"avtoplaneta/pkg/grpcserver"
	"avtoplaneta/pkg/logger"

	"auth-service/internal/config"
	"auth-service/internal/domain"
	"auth-service/internal/security"
	"auth-service/internal/service"
)

// AuthGRPCServer реализует интерфейс authv1.AuthServiceServer
type AuthGRPCServer struct {
	authv1.UnimplementedAuthServiceServer
	authService  service.AuthService
	sessionStore security.SessionStore
	config       *config.Config
}

// NewAuthGRPCServer создает новый экземпляр AuthGRPCServer
func NewAuthGRPCServer(
	authService service.AuthService,
	sessionStore security.SessionStore,
	config *config.Config,
) *AuthGRPCServer {
	return &AuthGRPCServer{
		authService:  authService,
		sessionStore: sessionStore,
		config:       config,
	}
}

func mapServiceErrorToGRPC(err error) error {
	var domErr *domain.DomainError
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return status.Error(codes.NotFound, "пользователь не найден")
	case errors.Is(err, domain.ErrConflict) && errors.As(err, &domErr):
		return status.Error(codes.AlreadyExists, domErr.Message)
	case errors.Is(err, domain.ErrValidation) && errors.As(err, &domErr):
		return status.Error(codes.InvalidArgument, domErr.Message)
	case errors.As(err, &domErr):
		return status.Error(codes.InvalidArgument, domErr.Message)
	default:
		return status.Error(codes.Internal, "внутренняя ошибка сервера")
	}
}

func (s *AuthGRPCServer) ValidateSession(ctx context.Context, req *authv1.ValidateSessionRequest) (*authv1.ValidateSessionResponse, error) {
	if req.GetAuthorization() != "" {
		tokenString := req.GetAuthorization()
		if strings.HasPrefix(tokenString, "Bearer ") {
			tokenString = strings.TrimSpace(strings.TrimPrefix(tokenString, "Bearer "))
		}
		claims, err := security.ValidateJWTToken(tokenString, s.config.JWTSecret)
		if err != nil {
			return &authv1.ValidateSessionResponse{Valid: false}, nil
		}
		user, err := s.authService.GetCurrentUser(ctx, claims.UserID)
		if err != nil {
			return &authv1.ValidateSessionResponse{Valid: false}, nil
		}
		if claims.TokenVersion != user.EffectiveTokenVersion() {
			return &authv1.ValidateSessionResponse{Valid: false}, nil
		}
		return &authv1.ValidateSessionResponse{
			Valid: true,
			User:  user.ToProto(),
		}, nil
	}

	if req.GetSessionCookie() != "" && s.sessionStore != nil {
		userID, tokenVersion, hasVersion, err := security.ValidateSessionCookieWithVersion(s.sessionStore, req.GetSessionCookie())
		if err != nil {
			return &authv1.ValidateSessionResponse{Valid: false}, nil
		}
		user, err := s.authService.GetCurrentUser(ctx, userID)
		if err != nil {
			return &authv1.ValidateSessionResponse{Valid: false}, nil
		}
		if hasVersion && tokenVersion != user.EffectiveTokenVersion() {
			return &authv1.ValidateSessionResponse{Valid: false}, nil
		}
		return &authv1.ValidateSessionResponse{
			Valid: true,
			User:  user.ToProto(),
		}, nil
	}

	return &authv1.ValidateSessionResponse{Valid: false}, nil
}

func (s *AuthGRPCServer) GetUser(ctx context.Context, req *authv1.GetUserRequest) (*authv1.GetUserResponse, error) {
	user, err := s.authService.GetCurrentUser(ctx, req.GetId())
	if err != nil {
		return nil, mapServiceErrorToGRPC(err)
	}
	return &authv1.GetUserResponse{User: user.ToProto()}, nil
}

func (s *AuthGRPCServer) GetUsers(ctx context.Context, req *authv1.GetUsersRequest) (*authv1.GetUsersResponse, error) {
	users, err := s.authService.GetUsers(ctx)
	if err != nil {
		return nil, status.Error(codes.Internal, "не удалось получить пользователей")
	}

	protoUsers := make([]*authv1.User, len(users))
	for i, u := range users {
		protoUsers[i] = u.ToProto()
	}

	return &authv1.GetUsersResponse{Users: protoUsers}, nil
}

func (s *AuthGRPCServer) CreateUser(ctx context.Context, req *authv1.CreateUserRequest) (*authv1.CreateUserResponse, error) {
	user, err := s.authService.CreateUser(ctx, domain.UserFromCreateProto(req))
	if err != nil {
		return nil, mapServiceErrorToGRPC(err)
	}
	return &authv1.CreateUserResponse{User: user.ToProto()}, nil
}

func (s *AuthGRPCServer) UpdateUser(ctx context.Context, req *authv1.UpdateUserRequest) (*authv1.UpdateUserResponse, error) {
	user, err := s.authService.UpdateUser(ctx, req.GetId(), domain.UserFromUpdateProto(req))
	if err != nil {
		return nil, mapServiceErrorToGRPC(err)
	}
	return &authv1.UpdateUserResponse{User: user.ToProto()}, nil
}

func (s *AuthGRPCServer) DeleteUser(ctx context.Context, req *authv1.DeleteUserRequest) (*authv1.DeleteUserResponse, error) {
	if err := s.authService.DeleteUser(ctx, req.GetId()); err != nil {
		return nil, mapServiceErrorToGRPC(err)
	}
	return &authv1.DeleteUserResponse{}, nil
}

func (s *AuthGRPCServer) LogActivity(ctx context.Context, req *authv1.LogActivityRequest) (*authv1.LogActivityResponse, error) {
	user, err := s.authService.GetCurrentUser(ctx, req.GetUserId())
	if err != nil {
		user = &domain.User{
			ID:    req.GetUserId(),
			Name:  req.GetUserName(),
			Email: req.GetUserEmail(),
		}
	}

	var resourceID *int64
	if req.GetResourceId() != 0 {
		rid := req.GetResourceId()
		resourceID = &rid
	}

	if err := s.authService.LogUserActivity(ctx, user, req.GetAction(), req.GetResourceType(), resourceID, req.GetDetails(), req.GetIpAddress(), req.GetUserAgent()); err != nil {
		slog.WarnContext(ctx, "Failed to log activity via gRPC", logger.Err(err))
	}

	return &authv1.LogActivityResponse{}, nil
}

func (s *AuthGRPCServer) GetActivityLogs(ctx context.Context, req *authv1.GetActivityLogsRequest) (*authv1.GetActivityLogsResponse, error) {
	filters := domain.ActivityLogFilters{
		Action:       req.GetAction(),
		ResourceType: req.GetResourceType(),
		Limit:        int(req.GetLimit()),
		Cursor:       req.GetCursor(),
	}

	if req.GetUserId() != 0 {
		uid := req.GetUserId()
		filters.UserID = &uid
	}
	if req.GetStartDate() != nil {
		t := req.GetStartDate().AsTime()
		filters.StartDate = &t
	}
	if req.GetEndDate() != nil {
		t := req.GetEndDate().AsTime()
		filters.EndDate = &t
	}

	if filters.Limit == 0 {
		filters.Limit = 100
	}

	page, err := s.authService.GetUserActivityLogs(ctx, filters)
	if err != nil {
		if errors.Is(err, domain.ErrValidation) {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		return nil, status.Error(codes.Internal, "не удалось получить логи")
	}

	protoLogs := make([]*authv1.ActivityLog, len(page.Logs))
	for i, l := range page.Logs {
		protoLogs[i] = l.ToProto()
	}

	return &authv1.GetActivityLogsResponse{
		Logs:       protoLogs,
		Total:      int32(len(protoLogs)),
		NextCursor: page.NextCursor,
		HasMore:    page.HasMore,
	}, nil
}

func (s *AuthGRPCServer) GetServerStatus(ctx context.Context, req *authv1.GetServerStatusRequest) (*authv1.GetServerStatusResponse, error) {
	totalUsers, err := s.authService.GetTotalUsersCount(ctx)
	if err != nil {
		totalUsers = 0
	}

	var memStats runtime.MemStats
	runtime.ReadMemStats(&memStats)

	return &authv1.GetServerStatusResponse{
		Status:        "ok",
		UptimeSeconds: 0,
		TotalUsers:    int32(totalUsers),
		MemoryUsageMb: float64(memStats.Alloc) / 1024 / 1024,
		Goroutines:    int32(runtime.NumGoroutine()),
	}, nil
}

func (s *AuthGRPCServer) GetServerLogs(ctx context.Context, req *authv1.GetServerLogsRequest) (*authv1.GetServerLogsResponse, error) {
	logs := []*authv1.ServerLog{
		{
			Timestamp: time.Now().Format(time.RFC3339),
			Level:     "INFO",
			Message:   "Server started successfully",
			Source:    "auth-service",
		},
		{
			Timestamp: time.Now().Add(-time.Minute).Format(time.RFC3339),
			Level:     "INFO",
			Message:   "All services are running",
			Source:    "auth-service",
		},
	}
	return &authv1.GetServerLogsResponse{Logs: logs}, nil
}

// StartGRPCServer запускает gRPC сервер на указанном порту с поддержкой graceful shutdown
func StartGRPCServer(
	ctx context.Context,
	authService service.AuthService,
	sessionStore security.SessionStore,
	cfg *config.Config,
	port string,
) error {
	srv := grpcserver.New("auth.v1.AuthService", port)
	authv1.RegisterAuthServiceServer(srv.RawServer(), NewAuthGRPCServer(authService, sessionStore, cfg))
	return srv.Run(ctx)
}
