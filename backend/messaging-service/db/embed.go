package db

import "embed"

// MigrationsFS содержит встроенные SQL-миграции сервиса messaging-service.
//
//go:embed migrations/*.up.sql
var MigrationsFS embed.FS
