package domain

import (
	_ "context"
	_ "example/internal/repository" // want "layerboundary: internal/domain must not import"
)
