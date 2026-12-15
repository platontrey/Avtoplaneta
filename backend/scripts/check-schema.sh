#!/usr/bin/env bash
# Проверка структуры схемы БД микросервисов Avtoplaneta:
# - Отсутствие устаревшего дубля internal/repository/migrations/
# - Наличие единого db/embed.go (MigrationsFS)
# - Наличие декларативного Source of Truth db/schema/main.sql и db/schema/tables/
# - Настройка sqlc.yaml на db/schema/tables/

set -euo pipefail

BACKEND_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ERRORS=0

for mod in auth-service orders-service parts-service messaging-service template-service; do
    svc_dir="${BACKEND_DIR}/${mod}"
    [ -d "${svc_dir}" ] || continue

    echo ">>> check-schema: ${mod}"

    if [ -d "${svc_dir}/internal/repository/migrations" ]; then
        echo "❌ [${mod}] Найден устаревший дубль internal/repository/migrations/ — используйте db/embed.go" >&2
        ERRORS=$((ERRORS + 1))
    fi

    if [ ! -f "${svc_dir}/db/embed.go" ] || ! grep -qE '//go:embed\s+migrations/\*\.up\.sql' "${svc_dir}/db/embed.go"; then
        echo "❌ [${mod}] Отсутствует db/embed.go с //go:embed migrations/*.up.sql" >&2
        ERRORS=$((ERRORS + 1))
    fi

    if [ ! -f "${svc_dir}/db/schema/main.sql" ] || [ ! -d "${svc_dir}/db/schema/tables" ]; then
        echo "❌ [${mod}] Отсутствует декларативная схема db/schema/main.sql или db/schema/tables/" >&2
        ERRORS=$((ERRORS + 1))
    fi

    if [ ! -f "${svc_dir}/sqlc.yaml" ] || ! grep -qE 'schema:\s*"db/schema/tables/"' "${svc_dir}/sqlc.yaml"; then
        echo "❌ [${mod}] sqlc.yaml должен указывать schema: \"db/schema/tables/\"" >&2
        ERRORS=$((ERRORS + 1))
    fi
done

if [ "${ERRORS}" -gt 0 ]; then
    echo "Найдено ошибок структуры схемы БД: ${ERRORS}" >&2
    exit 1
fi

echo "All service DB schemas follow the unified db/schema + db/embed.go standard!"
