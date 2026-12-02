#!/usr/bin/env bash
set -e

# ==============================================================================
# Скрипт прямого защищенного деплоя Avtoplaneta на боевой сервер по SSH
# Использование: ./scripts/deploy.sh [SERVER_HOST] [SERVER_USER] [SERVICES...]
# По умолчанию: 192.168.1.108 (LAN) или передайте Tailscale IP 100.110.240.91
# ==============================================================================

SERVER_HOST="${1:-192.168.1.108}"
SERVER_USER="${2:-avtoplaneta}"
REMOTE_DIR="/opt/avtoplaneta"
shift $(( $# >= 2 ? 2 : $# ))
SERVICES=("$@")
if [ "${#SERVICES[@]}" -eq 0 ]; then
  SERVICES=(auth-service parts-service orders-service messaging-service export-service frontend)
fi

echo "=== [1/4] Проверка подключения к серверу $SERVER_USER@$SERVER_HOST ==="
ssh -o ConnectTimeout=10 "$SERVER_USER@$SERVER_HOST" "echo 'Подключение успешно: \$(whoami)@\$(hostname)'"

echo "=== [2/4] Синхронизация файлов проекта (исключая секреты и acme.json) ==="
rsync -avz --delete \
  --exclude='.git' \
  --exclude='.env*' \
  --exclude='.deployed_sha' \
  --exclude='backend/.env*' \
  --exclude='docker-compose.override.yml' \
  --exclude='traefik/acme.json' \
  --exclude='traefik/acme-*.json' \
  --exclude='logs/' \
  --exclude='*.log' \
  --exclude='uploads/' \
  ./ "$SERVER_USER@$SERVER_HOST:$REMOTE_DIR/"

echo "=== [3/4] Параллельная сборка Docker образов на сервере ==="
ssh "$SERVER_USER@$SERVER_HOST" bash -s -- "${SERVICES[@]}" << 'EOF'
set -e
export DOCKER_BUILDKIT=1
export COMPOSE_DOCKER_CLI_BUILD=1
cd /opt/avtoplaneta

# Убеждаемся, что права на acme.json выставлены корректно
mkdir -p traefik
touch traefik/acme.json
chmod 600 traefik/acme.json

docker compose build --parallel "$@"

echo "=== [4/4] Перезапуск контейнеров ==="
docker compose up -d --remove-orphans
docker image prune -f

echo "=== Статус запущенных сервисов ==="
docker compose ps
EOF

echo "=============================================================================="
echo " Деплой успешно завершен!"
echo "=============================================================================="
