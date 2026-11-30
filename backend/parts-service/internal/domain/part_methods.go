package domain

import (
	"errors"

	"avtoplaneta/pkg/constants"
)

var (
	ErrValidation            = errors.New("ошибка валидации")
	ErrPartNotFound          = errors.New("part not found")
	ErrPartMarkedForDeletion = errors.New("part is marked for deletion")
	ErrInvalidStockAmount    = errors.New("stock operation amount must be greater than zero")
	ErrInsufficientQuantity  = errors.New("insufficient part quantity for decrease operation")
	ErrPartAlreadySold       = errors.New("part is already sold out and depleted")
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

// IsVisible возвращает true, если деталь видима в поисковой выдаче и каталогах (quantity >= 0)
func (p *Part) IsVisible() bool {
	return constants.IsVisiblePart(int32(p.Quantity))
}

// IsSoldOut возвращает true, если деталь списана/продана (quantity == -1)
func (p *Part) IsSoldOut() bool {
	return p.Quantity == constants.PartQuantitySold
}

// IsDefective возвращает true, если позиция из дефектной ведомости (quantity == 0)
func (p *Part) IsDefective() bool {
	return p.Quantity == constants.PartQuantityDefective
}

// CanDecreaseQuantity проверяет, достаточно ли остатка для списания количества amount
func (p *Part) CanDecreaseQuantity(amount int) error {
	if amount <= 0 {
		return ErrInvalidStockAmount
	}
	if p.ToDeleteAt != nil {
		return ErrPartMarkedForDeletion
	}
	if p.IsSoldOut() {
		return ErrPartAlreadySold
	}
	if p.Quantity < amount {
		return ErrInsufficientQuantity
	}
	return nil
}
