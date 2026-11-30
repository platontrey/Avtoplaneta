package domain

import (
	"context"
	"time"
)

type contextKey string

const actorUserIDContextKey contextKey = "actor_user_id"

// WithActorUserID сохраняет ID пользователя-инициатора (например, администратора) в контексте.
func WithActorUserID(ctx context.Context, userID int64) context.Context {
	return context.WithValue(ctx, actorUserIDContextKey, userID)
}

// ActorUserIDFromContext извлекает ID пользователя-инициатора из контекста.
func ActorUserIDFromContext(ctx context.Context) (int64, bool) {
	if ctx == nil {
		return 0, false
	}
	id, ok := ctx.Value(actorUserIDContextKey).(int64)
	return id, ok && id > 0
}

// User модель учетной записи пользователя
type User struct {
	ID           int64  `json:"id"`
	TokenVersion int64  `json:"-"`
	Username     string `json:"username"`
	Email        string `json:"email"`
	Name         string `json:"name"`
	Initials     string `json:"initials,omitempty"`
	INN          string `json:"inn,omitempty"`
	Provider     string `json:"provider"`
	Role         string `json:"role"`
	Password     string `json:"-"`
	AvatarURL    string `json:"avatar_url,omitempty"`
}

// EffectiveTokenVersion возвращает нормализованную версию токенов (минимум 1).
func (u *User) EffectiveTokenVersion() int64 {
	if u == nil || u.TokenVersion <= 0 {
		return 1
	}
	return u.TokenVersion
}

// UpdateProfileInput параметры домена для редактирования собственного профиля
type UpdateProfileInput struct {
	Name     string
	Username string
	INN      string
}

// UserActivityLog запись в журнале активности пользователей
type UserActivityLog struct {
	ID           int64     `json:"id"`
	UserID       int64     `json:"user_id"`
	UserName     string    `json:"user_name"`
	UserEmail    string    `json:"user_email"`
	Action       string    `json:"action"`
	ResourceType string    `json:"resource_type"`
	ResourceID   *int64    `json:"resource_id,omitempty"`
	Details      string    `json:"details,omitempty"`
	IPAddress    string    `json:"ip_address,omitempty"`
	UserAgent    string    `json:"user_agent,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

// CreateUserInput параметры домена для создания пользователя
type CreateUserInput struct {
	Username  string
	Email     string
	Name      string
	Initials  string
	INN       string
	Password  string
	Role      string
	AvatarURL string
}

// UpdateUserInput параметры домена для обновления пользователя
type UpdateUserInput struct {
	Username  string
	Name      string
	Email     string
	Initials  string
	INN       string
	Role      string
	AvatarURL string
}

// UpdateUserParams параметры для репозитория обновления пользователя
type UpdateUserParams struct {
	Username  string
	Name      string
	Email     string
	Initials  string
	INN       string
	Role      string
	AvatarURL *string
}

// ActivityLogFilters фильтры для выборки логов активности
type ActivityLogFilters struct {
	UserID          *int64
	Action          string
	ResourceType    string
	UsefulOnly      bool
	StartDate       *time.Time
	EndDate         *time.Time
	Limit           int
	Cursor          string
	CursorCreatedAt *time.Time
	CursorID        int64
}

// ActivityLogPage страница логов активности с keyset-курсором.
type ActivityLogPage struct {
	Logs       []UserActivityLog `json:"logs"`
	NextCursor string            `json:"next_cursor,omitempty"`
	HasMore    bool              `json:"has_more"`
}

// NonUsefulActions действия, отфильтровываемые при UsefulOnly
var NonUsefulActions = []string{
	"view_parts",
	"search_parts",
	"view_part_details",
	"view_vehicle_catalog",
	"view_part_catalog",
	"get_user_info",
}
