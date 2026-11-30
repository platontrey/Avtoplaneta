package domain

import "errors"

var (
	// ErrAccessDenied возвращается при отсутствии прав на ресурс
	ErrAccessDenied = errors.New("access denied")
	// ErrNotFound возвращается, когда сущность не найдена
	ErrNotFound = errors.New("not found")
	// ErrInvalidInput возвращается при некорректных входных данных
	ErrInvalidInput = errors.New("invalid input")
)
