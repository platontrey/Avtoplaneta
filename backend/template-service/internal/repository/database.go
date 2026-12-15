package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"avtoplaneta/pkg/postgres"
	"template-service/db"
	"template-service/internal/config"
)

// InitDB инициализирует пул подключений к PostgreSQL и накатывает миграции через pkg/postgres
func InitDB(cfg *config.Config) (*pgxpool.Pool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := postgres.Connect(ctx, postgres.DefaultConfig(cfg.DatabaseURL))
	if err != nil {
		return nil, fmt.Errorf("ошибка инициализации PostgreSQL: %w", err)
	}

	if err := postgres.RunMigrations(ctx, pool, db.MigrationsFS, "migrations"); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ошибка запуска миграций: %w", err)
	}

	return pool, nil
}
