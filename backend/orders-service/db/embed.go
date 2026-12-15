package db

import "embed"

// MigrationsFS содержит встроенные SQL-миграции сервиса orders-service.
//
//go:embed migrations/*.up.sql
var MigrationsFS embed.FS
