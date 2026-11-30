# Наблюдаемость и мониторинг Avtoplaneta (`MONITORING-README.md`)

Актуальный стек наблюдаемости **Avtoplaneta** развёрнут в [`docker-compose.yml`](docker-compose.yml) и включает сбор метрик, распределённый трейсинг, централизованные логи и алертинг.

---

## Архитектура стека наблюдаемости

```
Микросервисы (auth, parts, orders, messaging, export)
  ├── /metrics ────────────────────► Prometheus (:9090) ──► Alertmanager (:9093) ──► Telegram / Email
  │                                        ▲
  │   (Node Exporter :9100, cAdvisor :8080)┘
  │
  ├── OTLP gRPC (:4317) / HTTP (:4318) ──► Grafana Tempo 3.0 (:3200)
  │
  └── JSON-логи (log/slog + trace_id) ───► Promtail ──► Grafana Loki (:3100)
                                                             │
                                                             ▼
                                                Grafana (:3000, provisioning)
```

---

## Компоненты стека в `docker-compose.yml`

| Сервис | Порт (localhost / внутр.) | Конфигурация | Назначение |
| :--- | :--- | :--- | :--- |
| **prometheus** | `127.0.0.1:9090` | `prometheus.yml`, `alert.rules.yml` | Сбор метрик сервисов, хоста и контейнеров (каждые `15s`) |
| **alertmanager** | `127.0.0.1:9093` | `alertmanager/alertmanager.yml`, `entrypoint.sh` | Маршрутизация алертов в Telegram (`ALERT_TELEGRAM_*`) и Email (`ALERT_EMAIL_*`) |
| **node-exporter** | `:9100` (внутр.) | — | CPU, RAM, диск, температура/RAPL (`--collector.rapl`) и ОС хоста |
| **cadvisor** | `:8080` (внутр.) | `--docker_only=true`, `15s` | Потребление CPU/памяти/сети каждого Docker-контейнера |
| **grafana** | `3000:3000` | `grafana/provisioning/` | Единый UI (`ru-RU`) для дашбордов Prometheus, логов Loki и трейсов Tempo |
| **tempo** | `:3200` HTTP, `:4317` OTLP gRPC, `:4318` OTLP HTTP | `tempo/tempo.yaml` | Хранение и поиск распределённых трейсов (W3C Trace Context) |
| **loki** | `127.0.0.1:3100` | `loki/loki-config.yaml` | Централизованное хранилище логов (schema v13 TSDB) |
| **promtail** | (агент) | `promtail/promtail-config.yaml` | Сбор stdout-логов Docker-контейнеров в Loki |

> Все микросервисы подключают единую инструментацию из `backend/pkg/`: `pkg/metrics`, `pkg/logger` (`log/slog` с `trace_id`/`span_id`), `pkg/tracing` (OTLP) и `pkg/postgres` / `pkg/redisclient` / `pkg/grpcserver` / `pkg/grpcclient`.

---

## Собираемые метрики и targets

### 1. Targets в `prometheus.yml`
Prometheus опрашивает эндпоинты `/metrics` следующих микросервисов и экспортеров:
- `parts-service:8081` (`/metrics`)
- `orders-service:8082` (`/metrics`)
- `auth-service:8083` (`/metrics`)
- `messaging-service:8084` (`/metrics`)
- `export-service:8085` (`/metrics`)
- `template-service:8090` (`/metrics`)
- `node-exporter:9100`, `cadvisor:8080`, `localhost:9090`

### 2. Ключевые группы метрик (`backend/pkg/metrics`)
- **HTTP (`metrics.GinMiddleware`):**
  - `avtoplaneta_http_requests_total{method, endpoint, status}` — маршруты нормализуются через `c.FullPath()` во избежание High Cardinality.
  - `avtoplaneta_http_request_duration_seconds{method, endpoint}` — гистограмма задержек.
  - `avtoplaneta_http_requests_errors_total{method, endpoint, status}` — ошибки `4xx`/`5xx`.
- **Transactional Outbox (`metrics.NewOutboxMetrics`):**
  - счётчики обработанных, ретраенных и зависших/failed событий `outbox_events` по каждому сервису и типу события.
- **Health probes (`backend/pkg/health`):**
  - `/health/live` (`/live`) — liveness процесса.
  - `/health/ready` (`/ready`, `/health`) — readiness с параллельным опросом PostgreSQL, Redis и зависимых компонентов (`503 Service Unavailable` при деградации).

---

## Запуск и проверка стека

```bash
# Поднять весь стек мониторинга через Docker Compose
docker compose up -d prometheus alertmanager node-exporter cadvisor tempo loki promtail grafana

# Проверить статус контейнеров и targets Prometheus
docker compose ps
curl -s http://127.0.0.1:9090/api/v1/targets | jq '.data.activeTargets[] | {job: .labels.job, health: .health}'

# Проверить готовность отдельных сервисов
docker compose logs -f tempo loki prometheus alertmanager grafana
```

Доступ к **Grafana**: `http://localhost:3000` (учётные данные по умолчанию из `.env`: `GRAFANA_USER` / `GRAFANA_PASSWORD`, provisioning источников данных Prometheus/Loki/Tempo подключён автоматически из `grafana/provisioning/`).

---

## Быстрая диагностика (Troubleshooting)

- **Нет трейсов в Tempo:** проверьте переменную `OTEL_EXPORTER_OTLP_ENDPOINT=tempo:4317` у микросервисов и логи `docker compose logs tempo`.
- **Логи в Loki не коррелируют с трейсами:** убедитесь, что в Go-коде логгер вызывается через `slog.*Context(ctx, ...)` (`avtolint` контролирует передачу `ctx`).
- **Нет данных в Prometheus target:** проверьте, что сервис запущен в сети `avtoplaneta_network`, отдаёт `/metrics` и проходит `docker compose logs prometheus`.
- **Растут ретраи Outbox:** проверьте таблицу `outbox_events` в соответствующей БД или запустите сухую проверку `cd backend && make reconcile-dry-run`.
