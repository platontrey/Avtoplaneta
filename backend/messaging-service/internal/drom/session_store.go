package drom

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// DefaultSessionFile — путь по умолчанию для хранения сессии Drom.
const DefaultSessionFile = "drom_session.json"

// SessionCookie представляет одну cookie в файле сессии Drom.
type SessionCookie struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// SessionData хранит сериализованный список cookie для запросов к Drom.
type SessionData struct {
	Cookies []SessionCookie `json:"cookies"`
}

type sessionStore struct {
	path string
	mu   sync.RWMutex
}

func newSessionStore(path string) *sessionStore {
	if path == "" {
		path = DefaultSessionFile
	}
	return &sessionStore{
		path: path,
	}
}

func (st *sessionStore) Read() (*SessionData, error) {
	st.mu.RLock()
	data, err := os.ReadFile(st.path)
	st.mu.RUnlock()
	if err != nil {
		return nil, fmt.Errorf("failed to read drom session: %w", err)
	}

	var session SessionData
	if err := json.Unmarshal(data, &session); err != nil {
		return nil, fmt.Errorf("failed to parse drom session: %w", err)
	}
	return &session, nil
}

func (st *sessionStore) WriteAtomic(data []byte) error {
	st.mu.Lock()
	defer st.mu.Unlock()

	dir := filepath.Dir(st.path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0750); err != nil {
			return fmt.Errorf("create session dir: %w", err)
		}
	}

	tmp, err := os.CreateTemp(dir, ".drom_session.*.tmp")
	if err != nil {
		return fmt.Errorf("create temp session file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp session file: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp session file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp session file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp session file: %w", err)
	}
	if err := os.Rename(tmpPath, st.path); err != nil {
		return fmt.Errorf("rename temp session file: %w", err)
	}
	cleanup = false
	return nil
}

func (st *sessionStore) Delete() error {
	st.mu.Lock()
	defer st.mu.Unlock()

	if err := os.Remove(st.path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to remove drom session: %w", err)
	}
	return nil
}
