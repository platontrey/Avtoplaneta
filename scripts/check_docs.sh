#!/usr/bin/env bash
# Проверка актуальности и синхронности документации Avtoplaneta:
# 1. Паритет правил AGENTS.md <-> .agents/AGENTS.md
# 2. Паритет документации с зеркалом frontend/src/docs/* (sync-docs.js)
# 3. Наличие журнала ADR (docs/DECISIONS.md) и автокарты (docs/CODE_MAP.md)
# 4. Покрытие всех пакетов backend/pkg/* и утилит backend/tools/* в документации

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
cd "$REPO_ROOT"

ERRORS=0

fail() {
    echo "❌ [check-docs] $1" >&2
    ERRORS=$((ERRORS + 1))
}

# 1. Проверка паритета AGENTS.md и .agents/AGENTS.md
if [ ! -f "AGENTS.md" ] || [ ! -f ".agents/AGENTS.md" ]; then
    fail "Отсутствует AGENTS.md или .agents/AGENTS.md"
elif ! cmp -s "AGENTS.md" ".agents/AGENTS.md"; then
    fail "AGENTS.md и .agents/AGENTS.md рассинхронизированы (cp AGENTS.md .agents/AGENTS.md)"
fi

# 2. Проверка наличия журнала архитектурных решений и ссылок на него
if [ ! -f "docs/DECISIONS.md" ]; then
    fail "Отсутствует журнал архитектурных решений docs/DECISIONS.md"
else
    grep -q "DECISIONS.md" "README.md" || fail "README.md не содержит ссылки на docs/DECISIONS.md"
    grep -q "DECISIONS.md" "backend/ARCHITECTURE.md" || fail "backend/ARCHITECTURE.md не содержит ссылки на docs/DECISIONS.md"
fi

# 2.1. Проверка актуальности автогенерируемой карты паттернов и маршрутов (docs/CODE_MAP.md)
if [ -f "scripts/generate-code-map.mjs" ] && command -v node >/dev/null 2>&1; then
    node scripts/generate-code-map.mjs --check || fail "docs/CODE_MAP.md не актуален (выполните: cd frontend && npm run sync:docs)"
fi

# 3. Проверка синхронизации зеркала frontend/src/docs/*
DOC_PAIRS=(
    "operator-instructions.md:frontend/src/docs/operator-instructions.md"
    "manager-instructions.md:frontend/src/docs/manager-instructions.md"
    "backend/ARCHITECTURE.md:frontend/src/docs/ARCHITECTURE.md"
    "docs/DECISIONS.md:frontend/src/docs/DECISIONS.md"
    "docs/CODE_MAP.md:frontend/src/docs/CODE_MAP.md"
    "ORDERS_BUSINESS_LOGIC.md:frontend/src/docs/ORDERS_BUSINESS_LOGIC.md"
    "TRAEFIK-README.md:frontend/src/docs/TRAEFIK-README.md"
    "MONITORING-README.md:frontend/src/docs/MONITORING-README.md"
    "AvtoplanetaApp/README.md:frontend/src/docs/mobile-README.md"
    "frontend/README.md:frontend/src/docs/frontend-README.md"
    "scripts/migration/README.md:frontend/src/docs/migration-README.md"
    "README.md:frontend/src/docs/root-README.md"
)

for pair in "${DOC_PAIRS[@]}"; do
    src="${pair%%:*}"
    dst="${pair##*:}"
    if [ ! -f "$src" ]; then
        fail "Исходный файл документации не найден: $src"
        continue
    fi
    if [ ! -f "$dst" ]; then
        fail "Зеркало во фронтенде отсутствует: $dst (выполните: cd frontend && npm run sync:docs)"
        continue
    fi
    if ! cmp -s "$src" "$dst"; then
        fail "Документ $src != $dst (выполните: cd frontend && npm run sync:docs)"
    fi
done

# 4. Проверка, что все пакеты backend/pkg/* отражены в документации
for dir in backend/pkg/*/; do
    [ -d "$dir" ] || continue
    name="$(basename "$dir")"
    grep -q "pkg/$name" "backend/pkg/README.md" || fail "Пакет backend/pkg/$name не задокументирован в backend/pkg/README.md"
    grep -q "pkg/$name" "backend/ARCHITECTURE.md" || fail "Пакет backend/pkg/$name не задокументирован в backend/ARCHITECTURE.md"
    grep -q "pkg/$name" "AGENTS.md" || fail "Пакет backend/pkg/$name не включён в реестр AGENTS.md (§5.3)"
done

# 5. Проверка, что все утилиты backend/tools/* отражены в backend/ARCHITECTURE.md
for dir in backend/tools/*/; do
    [ -d "$dir" ] || continue
    name="$(basename "$dir")"
    grep -q "tools/$name" "backend/ARCHITECTURE.md" || fail "Утилита backend/tools/$name не задокументирована в backend/ARCHITECTURE.md"
done

if [ "$ERRORS" -gt 0 ]; then
    echo "Найдено ошибок документации: $ERRORS" >&2
    exit 1
fi

echo "✅ All documentation checks passed!"
