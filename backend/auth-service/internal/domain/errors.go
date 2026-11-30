package domain

import "errors"

var (
	// ErrValidation ошибка валидации входных данных.
	ErrValidation = errors.New("ошибка валидации")
	// ErrNotFound запрашиваемая сущность не найдена.
	ErrNotFound = errors.New("не найдено")
	// ErrConflict конфликт уникальности или состояния данных.
	ErrConflict = errors.New("конфликт данных")
	// ErrUnauthorized ошибка аутентификации или неверные учетные данные.
	ErrUnauthorized = errors.New("неверные учетные данные")
	// ErrForbidden доступ к операции запрещен.
	ErrForbidden = errors.New("доступ запрещен")
	// ErrRateLimited превышен лимит попыток.
	ErrRateLimited = errors.New("слишком много попыток входа")
)

// DomainError структурированная ошибка домена с безопасным для клиента сообщением.
type DomainError struct {
	Sentinel error
	Message  string
}

func (e *DomainError) Error() string {
	return e.Message
}

func (e *DomainError) Unwrap() error {
	return e.Sentinel
}

// NewDomainError создает доменную ошибку с привязкой к sentinel-ошибке.
func NewDomainError(sentinel error, message string) error {
	return &DomainError{
		Sentinel: sentinel,
		Message:  message,
	}
}
