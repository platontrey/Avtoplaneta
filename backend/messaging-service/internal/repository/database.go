package repository

import (
	"context"
	"embed"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"avtoplaneta/pkg/postgres"
	"messaging-service/internal/config"
)

//go:embed migrations/*.up.sql
var migrationsFS embed.FS

// InitDB подключается к PostgreSQL и применяет встроенные миграции
func InitDB(ctx context.Context, cfg *config.Config) (*pgxpool.Pool, error) {
	dbCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	pgCfg := postgres.Config{
		DatabaseURL:     cfg.DatabaseURL,
		MaxConns:        100,
		MinConns:        10,
		MaxConnLifetime: 30 * time.Minute,
		MaxConnIdleTime: 5 * time.Minute,
	}

	pool, err := postgres.Connect(dbCtx, pgCfg)
	if err != nil {
		return nil, fmt.Errorf("connect messaging db: %w", err)
	}

	if err := postgres.RunMigrations(dbCtx, pool, migrationsFS, "migrations"); err != nil {
		pool.Close()
		return nil, fmt.Errorf("run messaging migrations: %w", err)
	}

	return pool, nil
}
