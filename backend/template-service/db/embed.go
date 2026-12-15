package db

import "embed"

// MigrationsFS содержит встроенные SQL-миграции сервиса template-service.
//
//go:embed migrations/*.up.sql
var MigrationsFS embed.FS
