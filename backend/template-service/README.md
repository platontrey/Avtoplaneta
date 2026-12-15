# Эталонный микросервис Avtoplaneta (template-service)

Данный микросервис является **инженерным стандартом и эталоном чистой архитектуры** в монорепозитории Avtoplaneta. Он соответствует правилам [AGENTS.md](../../AGENTS.md) и используется для создания новых сервисов платформы.

---

## Архитектура слоев (Clean Architecture)

```
template-service/
├── Dockerfile                  # Оптимизированный мультистейдж Dockerfile с кешированием Go
├── sqlc.yaml                   # Конфигурация компилятора SQL -> Go
├── db/
│   ├── embed.go                # Единый //go:embed migrations/*.up.sql (MigrationsFS)
│   ├── schema/                 # Декларативный Source of Truth (main.sql, tables/*.sql, functions/*.sql)
│   ├── migrations/             # Сгенерированные инкрементальные SQL-миграции (make db-diff)
│   ├── queries/                # Типизированные SQL-запросы (*.sql)
│   └── sqlc/                   # Автогенерированный безопасный код sqlc
├── internal/
│   ├── config/                 # Загрузка env-переменных и настройка Structured Logger
│   ├── domain/                 # Чистые бизнес-модели, валидация и доменные ошибки
│   ├── repository/             # Слой данных (PostgreSQL pgx/v5 + sqlc, импортирует db.MigrationsFS)
│   ├── service/                # Бизнес-логика и сценарии использования (Use Cases)
│   ├── handler/                # HTTP-адаптеры (Gin, CORS, /health, Prometheus /metrics)
│   └── grpc/                   # gRPC-сервер с Reflection и Health Check
└── main.go                     # Точка входа: graceful shutdown, errgroup, DI
```

---

## Ключевые паттерны и стандарты

1. **База данных и декларативная схема (PostgreSQL + pgx/v5 + sqlc + pgschema):**
   - Никаких ORM. Запросы пишутся на чистом SQL в `db/queries/`.
   - **Единый Source of Truth:** актуальная структура таблиц, индексов, триггеров и параметров хранения (`WITH (fillfactor = 85)`) хранится в `db/schema/` (`tables/*.sql`), откуда `sqlc` генерирует Go-код (`schema: "db/schema/tables/"`).
   - **Единый `//go:embed` в `db/embed.go`:** рантайм-раннер `postgres.RunMigrations` использует `db.MigrationsFS` без дублирования файлов в `internal/repository/migrations/`.
   - **Генерация деплой-миграций:** после правки `db/schema/` выполните `cd backend && make db-diff SVC=<service> NAME=<name>`, проверьте `RENAME` / `fillfactor` / backfill и при необходимости прогоните `make db-schema-check`.
   - В рантайме миграции автоматически применяются и версионируются в таблице `schema_migrations`.

2. **Параллелизм и Graceful Shutdown:**
   - Серверы HTTP (`avtoplaneta/pkg/httpserver`) и gRPC запускаются через `errgroup.WithContext(ctx)`.
   - При получении `SIGINT` или `SIGTERM` контекст отменяется, соединения корректно закрываются без обрыва текущих запросов.

3. **Observability (Метрики и логирование):**
   - `GET /health` — проверка жизнеспособности сервиса.
   - `GET /metrics` — сбор метрик в формате Prometheus (RPS, latency p95/p99, статус-коды).
   - JSON-логирование в production (`slog` (JSON-хэндлер)).

4. **Безопасность контейнера:**
   - Мультистейдж сборка: компиляция в Alpine Go с кеш-моунтами `--mount=type=cache`, запуск в легковесном `alpine:3.19`.
   - Запуск под непривилегированным пользователем `appuser` (UID без root прав).
   - Встроенный Docker `HEALTHCHECK`.

5. **Полная интеграция платформенного SDK (`avtoplaneta/pkg`):**
   - **`pkg/httpserver`:** запуск HTTP с таймаутами и graceful shutdown.
   - **`pkg/grpcserver`:** запуск gRPC со встроенным `grpc_health_v1` и reflection.
   - **`pkg/postgres`:** подключение к БД и встроенный раннер миграций.
   - **`pkg/authcontext`:** валидация пользователей и ролей из Traefik ForwardAuth.
   - **`pkg/tracing`:** распределенная трассировка OpenTelemetry (Tempo/Jaeger).
   - **`pkg/redisclient`:** клиент Redis для кэширования и Redis Streams.
   - **`pkg/httpcache`:** HTTP кэширование по ETag / `If-None-Match` с ответом `304 Not Modified`.

---

## Как создать новый сервис из этого шаблона

Воспользуйтесь автоматическим генератором:
```bash
cd backend
make new-service NAME=billing PORT=8086 GRPC_PORT=9086
```

Скрипт автоматически:
1. Скопирует шаблон в `backend/billing-service`.
2. Переименует модули, порты и сущности.
3. Добавит новый сервис в `go.work` и `backend/Makefile`.
4. Сгенерирует код `sqlc generate` и выведет блок для `docker-compose.yml`.
