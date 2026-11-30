package cursor

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// ErrInvalidCursor возвращается при некорректном формате курсора пагинации.
var ErrInvalidCursor = errors.New("invalid pagination cursor")

type timeIDCursor struct {
	CreatedAt string `json:"t"`
	ID        int64  `json:"id"`
}

// EncodeJSON сериализует произвольную структуру курсора в URL-safe base64 без padding.
func EncodeJSON(v any) (string, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return "", fmt.Errorf("encode cursor: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// DecodeJSON декодирует URL-safe base64 курсор в dst с сохранением точности чисел (UseNumber).
func DecodeJSON(token string, dst any) error {
	if token == "" {
		return ErrInvalidCursor
	}
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidCursor, err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidCursor, err)
	}
	return nil
}

// EncodeTimeID кодирует пару (created_at, id) для keyset-пагинации WHERE (created_at, id) < ($1, $2).
func EncodeTimeID(createdAt time.Time, id int64) string {
	token, err := EncodeJSON(timeIDCursor{
		CreatedAt: createdAt.UTC().Format(time.RFC3339Nano),
		ID:        id,
	})
	if err != nil {
		return ""
	}
	return token
}

// DecodeTimeID декодирует курсор формата (created_at, id).
func DecodeTimeID(token string) (time.Time, int64, error) {
	var c timeIDCursor
	if err := DecodeJSON(token, &c); err != nil {
		return time.Time{}, 0, err
	}
	if c.ID <= 0 || c.CreatedAt == "" {
		return time.Time{}, 0, ErrInvalidCursor
	}
	t, err := time.Parse(time.RFC3339Nano, c.CreatedAt)
	if err != nil {
		return time.Time{}, 0, fmt.Errorf("%w: %v", ErrInvalidCursor, err)
	}
	return t, c.ID, nil
}
