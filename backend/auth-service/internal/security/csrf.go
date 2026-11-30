package security

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"strconv"
	"sync"
	"time"
)

type csrfToken struct {
	token     string
	expiresAt time.Time
}

// CSRFManager управляет генерацией, валидацией и очисткой токенов CSRF
type CSRFManager interface {
	GenerateToken(userID *int64) (string, error)
	ValidateToken(userID *int64, sessionToken, incomingToken string) bool
	Invalidate(userID int64)
	StartCleanup(ctx context.Context) error
}

type memoryCSRFManager struct {
	mu     sync.RWMutex
	tokens map[string]csrfToken
}

// NewCSRFManager создает новый менеджер CSRF токенов
func NewCSRFManager() CSRFManager {
	return &memoryCSRFManager{
		tokens: make(map[string]csrfToken),
	}
}

func constantTimeEqual(a, b string) bool {
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func (m *memoryCSRFManager) GenerateToken(userID *int64) (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", fmt.Errorf("не удалось сгенерировать криптостойкий CSRF токен: %w", err)
	}

	token := hex.EncodeToString(bytes)
	m.saveToken(userID, token)
	return token, nil
}

func (m *memoryCSRFManager) saveToken(userID *int64, token string) {
	if userID == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	key := strconv.FormatInt(*userID, 10)
	m.tokens[key] = csrfToken{
		token:     token,
		expiresAt: time.Now().Add(24 * time.Hour),
	}
}

func (m *memoryCSRFManager) ValidateToken(userID *int64, sessionToken, incomingToken string) bool {
	if incomingToken == "" {
		return false
	}

	if userID == nil {
		return constantTimeEqual(sessionToken, incomingToken)
	}

	key := strconv.FormatInt(*userID, 10)
	m.mu.RLock()
	stored, exists := m.tokens[key]
	m.mu.RUnlock()

	if !exists {
		// Fallback к проверке токена из подписанной cookie-сессии после рестарта сервиса
		return constantTimeEqual(sessionToken, incomingToken)
	}

	if time.Now().After(stored.expiresAt) {
		m.Invalidate(*userID)
		return false
	}

	return constantTimeEqual(stored.token, incomingToken)
}

func (m *memoryCSRFManager) Invalidate(userID int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.tokens, strconv.FormatInt(userID, 10))
}

// StartCleanup периодически очищает просроченные CSRF-токены до отмены контекста.
func (m *memoryCSRFManager) StartCleanup(ctx context.Context) error {
	ticker := time.NewTicker(30 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			now := time.Now()
			m.mu.Lock()
			for k, tok := range m.tokens {
				if now.After(tok.expiresAt) {
					delete(m.tokens, k)
				}
			}
			m.mu.Unlock()
		}
	}
}
