package handler

import "auth-service/internal/domain"

// UpdateProfileRequest запрос на редактирование собственного профиля.
type UpdateProfileRequest struct {
	Name     string `json:"name" binding:"required"`
	Username string `json:"username"`
	INN      string `json:"inn"`
}

// ChangePasswordRequest запрос на смену собственного пароля.
type ChangePasswordRequest struct {
	OldPassword string `json:"old_password" binding:"required"`
	NewPassword string `json:"new_password" binding:"required,min=8"`
}

// LoginResponse ответ при успешной аутентификации.
type LoginResponse struct {
	User         domain.User `json:"user"`
	Message      string      `json:"message"`
	Token        string      `json:"token,omitempty"`
	RefreshToken string      `json:"refresh_token,omitempty"`
	CSRFToken    string      `json:"csrf_token,omitempty"`
}

// CreateUserRequest запрос на создание пользователя.
type CreateUserRequest struct {
	Username  string `json:"username"`
	Email     string `json:"email"`
	Name      string `json:"name"`
	Initials  string `json:"initials"`
	INN       string `json:"inn"`
	Password  string `json:"password"`
	Role      string `json:"role"`
	AvatarURL string `json:"avatar_url,omitempty"`
}

// UpdateUserRequest запрос на обновление пользователя.
type UpdateUserRequest struct {
	Username  string `json:"username"`
	Name      string `json:"name"`
	Email     string `json:"email"`
	Initials  string `json:"initials"`
	INN       string `json:"inn"`
	Role      string `json:"role"`
	AvatarURL string `json:"avatar_url,omitempty"`
}
