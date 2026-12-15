#!/usr/bin/env bash
# Генерация инкрементальных SQL-миграций и проверка консистентности из декларативной схемы db/schema/
# с помощью pgschema и временного контейнера PostgreSQL 18.
#
# Использование:
#   bash scripts/db-diff.sh diff <service> <migration_name>
#   bash scripts/db-diff.sh check [service]

set -euo pipefail

BACKEND_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SERVICES=(auth-service orders-service parts-service messaging-service template-service)

find_pgschema() {
    if command -v pgschema >/dev/null 2>&1; then
        command -v pgschema
        return 0
    fi
    local gopath_bin
    gopath_bin="$(go env GOPATH 2>/dev/null || true)/bin/pgschema"
    if [ -x "${gopath_bin}" ]; then
        echo "${gopath_bin}"
        return 0
    fi
    if [ -x "${HOME}/go/bin/pgschema" ]; then
        echo "${HOME}/go/bin/pgschema"
        return 0
    fi
    return 1
}

PGSCHEMA_BIN="$(find_pgschema || true)"
if [ -z "${PGSCHEMA_BIN}" ]; then
    echo "❌ Утилита 'pgschema' не найдена. Установите её:" >&2
    echo "   go install github.com/pgplex/pgschema@v1.15.0" >&2
    exit 1
fi

if ! command -v docker >/dev/null 2>&1; then
    echo "❌ Требуется Docker для запуска изолированного PostgreSQL 18." >&2
    exit 1
fi

CONTAINER_NAME="avtoplaneta-pgschema-$$"
PG_PORT="${PGSCHEMA_LOCAL_PORT:-15488}"
TMP_DIR="$(mktemp -d)"

cleanup() {
    docker rm -f "${CONTAINER_NAME}" >/dev/null 2>&1 || true
    rm -rf "${TMP_DIR}"
}
trap cleanup EXIT

start_pg() {
    echo "🐘 Запуск временного PostgreSQL 18..."
    docker run -d --name "${CONTAINER_NAME}" \
        -e POSTGRES_PASSWORD=postgres \
        -p "127.0.0.1:${PG_PORT}:5432" \
        postgres:18-alpine >/dev/null

    for _ in $(seq 1 40); do
        if docker exec "${CONTAINER_NAME}" pg_isready -U postgres >/dev/null 2>&1; then
            break
        fi
        sleep 0.5
    done
    if ! docker exec "${CONTAINER_NAME}" pg_isready -U postgres >/dev/null 2>&1; then
        echo "❌ PostgreSQL не запустился вовремя." >&2
        exit 1
    fi

    docker exec -i "${CONTAINER_NAME}" psql -U postgres -c "CREATE DATABASE pgschema_plan_db;" >/dev/null
    docker exec -i "${CONTAINER_NAME}" psql -U postgres -d pgschema_plan_db -c "CREATE EXTENSION IF NOT EXISTS pg_trgm;" >/dev/null
}

apply_migrations_to_db() {
    local svc="$1"
    local db_name="$2"
    docker exec -i "${CONTAINER_NAME}" psql -U postgres -c "CREATE DATABASE ${db_name};" >/dev/null
    shopt -s nullglob
    local files=("${BACKEND_DIR}/${svc}/db/migrations/"*.up.sql)
    shopt -u nullglob
    IFS=$'\n' files=($(printf '%s\n' "${files[@]}" | sort))
    unset IFS

    for f in "${files[@]}"; do
        docker exec -i "${CONTAINER_NAME}" psql -U postgres -d "${db_name}" -v ON_ERROR_STOP=1 < "${f}" >/dev/null
    done
}

run_plan_sql() {
    local svc="$1"
    local db_name="$2"
    local out_sql="$3"
    "${PGSCHEMA_BIN}" plan \
        --host 127.0.0.1 --port "${PG_PORT}" --user postgres --password postgres \
        --db "${db_name}" --sslmode disable \
        --plan-host 127.0.0.1 --plan-port "${PG_PORT}" --plan-user postgres --plan-password postgres \
        --plan-db pgschema_plan_db --plan-sslmode disable \
        --file "${BACKEND_DIR}/${svc}/db/schema/main.sql" \
        --output-sql "${out_sql}" \
        --no-color
}

normalize_transactional_sql() {
    local raw_sql="$1"
    local out_sql="$2"
    python3 - "${raw_sql}" "${out_sql}" <<'PY'
import re
import sys

raw = open(sys.argv[1], encoding="utf-8").read()

# Удаляем блоки ожидания pgschema:wait (они не нужны внутри обычной транзакции миграции)
raw = re.sub(
    r'--\s*pgschema:wait[\s\S]*?(?=(?:--\s*Transaction Group|\Z))',
    '',
    raw,
)
# Удаляем служебные заголовки групп транзакций pgschema
raw = re.sub(r'^--\s*Transaction Group #\d+\s*\n', '', raw, flags=re.MULTILINE)
# postgres.RunMigrations выполняет миграцию внутри pgx.Tx, где CONCURRENTLY запрещён PostgreSQL
raw = re.sub(r'\b(CREATE|DROP)\s+(UNIQUE\s+)?INDEX\s+CONCURRENTLY\b', r'\1 \2INDEX', raw, flags=re.IGNORECASE)
raw = re.sub(r'\n{3,}', '\n\n', raw).strip()

header = (
    "-- Сгенерировано из db/schema/ через make db-diff.\n"
    "-- ВАЖНО: проверьте RENAME (вместо DROP+ADD), WITH (fillfactor/autovacuum) и backfill-данные.\n\n"
)
open(sys.argv[2], "w", encoding="utf-8").write(header + raw + "\n")
PY
}

cmd_diff() {
    local svc="${1:-}"
    local name="${2:-}"
    if [ -z "${svc}" ] || [ -z "${name}" ]; then
        echo "Использование: make db-diff SVC=<service> NAME=<migration_name>" >&2
        exit 1
    fi
    if [ ! -d "${BACKEND_DIR}/${svc}/db/schema" ]; then
        echo "❌ Сервис '${svc}' не найден или не содержит db/schema/." >&2
        exit 1
    fi

    start_pg
    local db_name="diff_$(echo "${svc}" | tr '-' '_')"
    apply_migrations_to_db "${svc}" "${db_name}"

    local raw_sql="${TMP_DIR}/plan.sql"
    local plan_out
    plan_out="$(run_plan_sql "${svc}" "${db_name}" "${raw_sql}")"
    echo "${plan_out}"

    if [ ! -s "${raw_sql}" ] || echo "${plan_out}" | grep -q "No changes detected."; then
        echo "✅ Изменений схемы не обнаружено — новая миграция не требуется."
        return 0
    fi

    local last_num=0
    shopt -s nullglob
    for f in "${BACKEND_DIR}/${svc}/db/migrations/"*.up.sql; do
        local base
        base="$(basename "${f}")"
        local prefix="${base%%_*}"
        if [[ "${prefix}" =~ ^[0-9]+$ ]]; then
            local val=$((10#${prefix}))
            if [ "${val}" -gt "${last_num}" ]; then
                last_num="${val}"
            fi
        fi
    done
    shopt -u nullglob

    local next_num
    next_num="$(printf "%06d" $((last_num + 1)))"
    local clean_name
    clean_name="$(echo "${name}" | tr '[:upper:] -' '[:lower:]__')"
    local up_file="${BACKEND_DIR}/${svc}/db/migrations/${next_num}_${clean_name}.up.sql"
    local down_file="${BACKEND_DIR}/${svc}/db/migrations/${next_num}_${clean_name}.down.sql"

    normalize_transactional_sql "${raw_sql}" "${up_file}"
    cat > "${down_file}" <<EOF
-- TODO: опишите откат миграции ${next_num}_${clean_name}, если требуется
SELECT 1;
EOF

    echo "✅ Сгенерирована миграция:"
    echo "   ${up_file}"
    echo "   ${down_file}"
    echo "🔄 Запуск sqlc generate для ${svc}..."
    (cd "${BACKEND_DIR}/${svc}" && sqlc generate)
}

cmd_check() {
    local target_svc="${1:-}"
    local list=("${SERVICES[@]}")
    if [ -n "${target_svc}" ]; then
        list=("${target_svc}")
    fi

    start_pg
    local drift=0
    for svc in "${list[@]}"; do
        [ -d "${BACKEND_DIR}/${svc}/db/schema" ] || continue
        local db_name="chk_$(echo "${svc}" | tr '-' '_')"
        apply_migrations_to_db "${svc}" "${db_name}"
        local raw_sql="${TMP_DIR}/${svc}.sql"
        local out
        out="$(run_plan_sql "${svc}" "${db_name}" "${raw_sql}")"
        if [ -s "${raw_sql}" ] && ! echo "${out}" | grep -q "No changes detected."; then
            echo "❌ [${svc}] Декларативная схема db/schema/ расходится с db/migrations/:" >&2
            cat "${raw_sql}" >&2
            drift=1
        else
            echo "✅ [${svc}] db/schema/ и db/migrations/ синхронизированы."
        fi
    done

    exit "${drift}"
}

case "${1:-}" in
    diff)
        cmd_diff "${2:-}" "${3:-}"
        ;;
    check)
        cmd_check "${2:-}"
        ;;
    *)
        echo "Использование:" >&2
        echo "  $0 diff <service> <migration_name>" >&2
        echo "  $0 check [service]" >&2
        exit 1
        ;;
esac
