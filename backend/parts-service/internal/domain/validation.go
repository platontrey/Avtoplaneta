package domain

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// ValidatePart выполняет валидацию данных запчасти
func ValidatePart(part *Part) error {
	if part == nil {
		return NewDomainError(ErrValidation, "данные запчасти не заданы")
	}
	if len(part.Name) > 255 {
		return NewDomainError(ErrValidation, "название слишком длинное")
	}
	if len(part.Description) > 1000 {
		return NewDomainError(ErrValidation, "описание слишком длинное")
	}
	if part.Quantity < 0 {
		return NewDomainError(ErrValidation, "количество должно быть не менее 0")
	}
	if math.IsNaN(part.Price) || math.IsInf(part.Price, 0) || part.Price < 0 {
		return NewDomainError(ErrValidation, "цена не может быть отрицательной")
	}
	return nil
}

func normalizeQuantity(value interface{}) (interface{}, error) {
	switch v := value.(type) {
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) || v != math.Trunc(v) {
			return nil, NewDomainError(ErrValidation, "количество должно быть целым числом")
		}
		intQty := int(v)
		if intQty < 0 {
			return nil, NewDomainError(ErrValidation, "количество должно быть не менее 0")
		}
		return intQty, nil
	case int:
		if v < 0 {
			return nil, NewDomainError(ErrValidation, "количество должно быть не менее 0")
		}
		return v, nil
	case int32:
		if v < 0 {
			return nil, NewDomainError(ErrValidation, "количество должно быть не менее 0")
		}
		return int(v), nil
	case int64:
		if v < 0 {
			return nil, NewDomainError(ErrValidation, "количество должно быть не менее 0")
		}
		return int(v), nil
	case string:
		trimmed := strings.TrimSpace(v)
		parsed, err := strconv.Atoi(trimmed)
		if err != nil {
			return nil, NewDomainError(ErrValidation, "неверный формат количества")
		}
		if parsed < 0 {
			return nil, NewDomainError(ErrValidation, "количество должно быть не менее 0")
		}
		return parsed, nil
	default:
		return nil, NewDomainError(ErrValidation, "неверный формат количества")
	}
}

func normalizePrice(value interface{}) (interface{}, error) {
	var parsed float64
	switch v := value.(type) {
	case float64:
		parsed = v
	case float32:
		parsed = float64(v)
	case int:
		parsed = float64(v)
	case int32:
		parsed = float64(v)
	case int64:
		parsed = float64(v)
	case string:
		p, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			return nil, NewDomainError(ErrValidation, "неверный формат цены")
		}
		parsed = p
	default:
		return nil, NewDomainError(ErrValidation, "неверный формат цены")
	}
	if math.IsNaN(parsed) || math.IsInf(parsed, 0) || parsed < 0 {
		return nil, NewDomainError(ErrValidation, "цена не может быть отрицательной")
	}
	return parsed, nil
}

func normalizeStatus(value interface{}) (bool, error) {
	switch v := value.(type) {
	case bool:
		return v, nil
	case string:
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "true", "1", "active", "yes", "on":
			return true, nil
		case "false", "0", "inactive", "no", "off":
			return false, nil
		}
	}
	return false, NewDomainError(ErrValidation, "неверный формат статуса")
}

func normalizePhotos(value interface{}) interface{} {
	photosArray, ok := value.([]interface{})
	if !ok {
		return value
	}
	photos := make(StringArray, len(photosArray))
	for i, v := range photosArray {
		if str, ok := v.(string); ok {
			photos[i] = str
		}
	}
	return photos
}

func resolveSinglePhoto(value interface{}, part *Part, updates map[string]interface{}) (StringArray, bool) {
	photoStr, ok := value.(string)
	if !ok || photoStr == "" {
		return nil, false
	}
	if _, hasPhotos := updates["photos"]; hasPhotos {
		return nil, false
	}
	if part != nil && len(part.Photos) > 0 {
		newPhotos := make(StringArray, len(part.Photos))
		copy(newPhotos, part.Photos)
		newPhotos[0] = photoStr
		return newPhotos, true
	}
	return StringArray{photoStr}, true
}

// ProcessPartUpdates обрабатывает и валидирует обновления полей запчасти
func ProcessPartUpdates(updates map[string]interface{}, part *Part) (map[string]interface{}, error) {
	processedUpdates := make(map[string]interface{})
	for key, value := range updates {
		switch key {
		case "name":
			if str, ok := value.(string); ok {
				if len(str) > 255 {
					return nil, NewDomainError(ErrValidation, "название слишком длинное")
				}
				processedUpdates[key] = str
			} else {
				processedUpdates[key] = value
			}
		case "description":
			if str, ok := value.(string); ok {
				if len(str) > 1000 {
					return nil, NewDomainError(ErrValidation, "описание слишком длинное")
				}
				processedUpdates[key] = str
			} else {
				processedUpdates[key] = value
			}
		case "quantity":
			val, err := normalizeQuantity(value)
			if err != nil {
				return nil, fmt.Errorf("quantity: %w", err)
			}
			processedUpdates[key] = val
		case "price":
			val, err := normalizePrice(value)
			if err != nil {
				return nil, fmt.Errorf("price: %w", err)
			}
			processedUpdates[key] = val
		case "status":
			status, err := normalizeStatus(value)
			if err != nil {
				return nil, err
			}
			processedUpdates[key] = status
		case "photo":
			if photos, ok := resolveSinglePhoto(value, part, updates); ok {
				processedUpdates["photos"] = photos
			}
			// НЕ добавляем "photo" в processedUpdates - этого поля нет в БД
		case "photos":
			processedUpdates[key] = normalizePhotos(value)
		case "id", "created_at", "updated_at", "deleted_at", "to_delete_at_formatted", "time_until_deletion", "toDeleteAtFormatted", "timeUntilDeletion", "photoPreview":
			// Игнорируем поля, которые не должны обновляться напрямую или существуют только на фронтенде
			continue
		default:
			processedUpdates[key] = value
		}
	}
	return processedUpdates, nil
}
