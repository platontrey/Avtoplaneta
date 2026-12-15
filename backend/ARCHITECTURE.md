# Документация по архитектуре проекта Avtoplaneta

> Все принятые архитектурные решения и паттерны фиксируются в журнале [docs/DECISIONS.md](../docs/DECISIONS.md).

## Обзор проекта

Проект Avtoplaneta представляет собой микросервисную архитектуру на языке Go для управления автозапчастями, заказами, клиентской базой, чатами и выгрузкой прайс-листов на классифайды.

## Общая архитектура

```
┌─────────────────┐       ┌───────────────────────────────────────────────────────────────┐
│ Web SPA (React) │◄─────►│ Traefik 3.x Edge Ingress (TLS, Routing, ForwardAuth, Limit)   │
│ Mobile (Flutter)│       └──────┬──────────┬───────────┬─────────────┬──────────────┬────┘
└─────────────────┘              │          │           │             │              │
                            /auth/*     /orders/*   /api/v1/*    /api/messaging  /uploads/pricelist.xml
                            /admin/*   /api/orders  /api/*       /api/v1/msg     /api/export/*
                            ┌────▼───┐  ┌───▼────┐  ┌───▼────┐   ┌────▼───┐      ┌───▼────┐
                            │ Auth   │  │ Orders │  │ Parts  │   │Messaging      │ Export │
                            │:8083   │  │:8082   │  │:8081   │   │:8084   │      │:8085   │
                            │gRPC9083│  │gRPC9082│  │gRPC9081│   │gRPC9084│      │        │
                            └────▲───┘  └───┬────┘  └───▲────┘   └────▲───┘      └───┬────┘
                                 │          │   gRPC    │             │              │
                                 │          └──────────►│◄────────────┼──────────────┘
                                 │   gRPC (Auth/Users)  │             │   bbolt +
                                 ├──────────────────────┴─────────────┘   StartXMLFlusher
                                 │                                             │
                                 │ Transactional Outbox (LISTEN/NOTIFY) + Redis Streams (XAUTOCLAIM)
                                 ▼
                   ┌──────────────────────────────────────────────────────────────────┐
                   │ Хранилища: PostgreSQL 16 (Database-per-Service)                  │
                   │            Redis (Кэш, Сессии, Streams) · Elasticsearch (CQRS)   │
                   │ Наблюдаемость: Tempo 3.0 (OTLP) · Loki/Promtail · Prometheus     │
                   │                Alertmanager · cAdvisor · Node Exporter · Grafana │
                   └──────────────────────────────────────────────────────────────────┘
```

## Компоненты системы

### 1. Frontend (Пользовательский интерфейс)

**Технологии:** React 19 + TypeScript + Vite + Tailwind CSS v4 + TanStack Query v5  
**Порт разработки:** `5173` (Nginx `:80` в Docker)

#### Основные функции и интеграция:
- **Центр документации:** интерактивный портал `/readme` со спецификацией OpenAPI/Swagger и зеркалом `.md` из [`frontend/src/docs/`](../frontend/src/docs) (`npm run sync:docs`).
- **Аутентификация и безопасность:** Cookie-based сессии / JWT (отслеживание отзыва через `token_version`), CSRF-защита и Traefik ForwardAuth.
- **Role-based UI и ролевые заказы:** отдельные представления для `admin`, `manager` и `operator` (включая скрытие цен и коммерческих полей от складского оператора).
- **Производительность:** INP < 200ms, параллельная загрузка фото, keyset-пагинация (`pkg/cursor`), debounced-поиск Elasticsearch.

---

## gRPC: Межсервисная коммуникация

### Обзор

Межсервисная коммуникация между микросервисами (`service ↔ service`) на 100% реализована через **gRPC (HTTP/2)** с Protocol Buffers (`backend/proto/`).

### Proto-файлы и генерация

```bash
cd backend
make proto        # Сборка Go-кода и api.swagger.json через Buf CLI
make proto-lint   # buf lint (категория STANDARD)
make proto-format # buf format -w
```

### Декларативная валидация Protovalidate (CEL) и Bigint Standard
- Входные Protobuf-сообщения валидируются через `buf.validate` (CEL) интерцептором `pkg/grpcserver.ValidationUnaryInterceptor()`.
- Все идентификаторы сущностей строго `int64` (`BIGSERIAL` в PostgreSQL), доступ к полям запросов — через `.Get...()`, маппинг домена — через `ToProto()` / `FromProto()`.

### Порты сервисов

| Сервис | HTTP порт | gRPC порт | Назначение |
|--------|-----------|-----------|------------|
| Auth Service | 8083 | 9083 | Валидация сессий (ForwardAuth), `token_version`, CRUD пользователей, аудит |
| Parts Service | 8081 | 9081 | Инвентарь запчастей, фото, дефектовки, полки, статистика и выручка |
| Orders Service | 8082 | 9082 | Заказы (3D-статусы), продажи, клиенты CRM, гарантированное списание |
| Messaging Service | 8084 | 9084 | Чаты, голосовые/текстовые сообщения, реакции, Drom API |
| Export Service | 8085 | — | Потоковый YML/XML прайс-лист для Drom.ru (`bbolt` + `StartXMLFlusher`) |

### Основные gRPC-вызовы (`service ↔ service`)

| От | Кому | RPC | Назначение |
|----|------|-----|------------|
| Orders Service | Parts Service | `DecreasePartQuantity`, `IncreasePartQuantity` | Идемпотентное списание/возврат остатков (`part_stock_operations`) |
| Orders Service | Parts Service | `GetPart` | Актуальные данные детали при оформлении заказа |
| Orders Service | Auth Service | `ValidateSession` | Валидация сессии и прав |
| Parts Service | Auth Service | `LogActivity` | Аудит действий операторов |
| Parts Service | Orders Service | `GetMonthlySales` | Аналитика продаж по месяцам |
| Parts, Messaging, Export | Auth Service | `GetUsers` | Профили пользователей и реквизиты продавцов (ИНН только для `export-service`) |
| Export Service | Parts Service | `ListPartsForExport`, `InventoryVersion` | Потоковая выгрузка позиций с `quantity >= 0` |

---

## Маршрутизация и Безопасность (Traefik Ingress & ForwardAuth)

В проекте используется edge-прокси **Traefik 3.x** ([`docker-compose.yml`](../docker-compose.yml) + `traefik/dynamic/middleware.yml`):

1. **Traefik ForwardAuth (`auth-service` `/auth/verify` и `/auth/verify-admin`):**
   - Возвращает `200 OK` с заголовками `X-User-ID`, `X-User-Role`, `X-User-Name`, `X-User-Email` (проверяются повторно внутри микросервисов через `pkg/ginmw.RequireAuth()` / `RequireRole()` — Zero-Trust).
2. **Метод-зависимое разделение и LAN-паритет:**
   - Публичный роутер витрины `parts-public` работает строго по `(Method(`GET`) || Method(`HEAD`))` (синтаксис Traefik v3) с `priority=500`.
   - Все мутирующие маршруты, загрузка фото, дефектовки, выручка (`/api/statistics/update-earnings`, `/api/v1/statistics/earnings`) и админ-маршруты (`/api/v1/admin/*`, `/api/admin/*`) обслуживаются через `parts-secure` с `priority=600` и middleware `auth-forward@file`.
   - Роутеры продублированы для внешнего домена (`${PUBLIC_DOMAIN:-avtoplaneta70.ru}`) и LAN/IP-адресов (`192.168.1.108`, `83.172.6.190`) с идентичной политикой ForwardAuth.

| Префикс | Сервис | Middleware / Правило | Описание |
|---------|--------|----------------------|----------|
| `/auth/*` | Auth (:8083) | Публичный / Сессионный | Вход, OAuth, `/auth/verify`, `/auth/me`, `/auth/logout` |
| `/admin/*` | Auth (:8083) | `auth-forward-admin` | Управление пользователями и логами активности |
| `GET/HEAD /uploads/*`, `/api/v1/inventory`, `/api/v1/statistics`, `/api/v1/parts/item/*` | Parts (:8081) | `parts-public` (`priority=500`) | Публичная витрина (с ETag/`If-None-Match`), справочники авто и полок |
| `/api/v1/parts/*`, `/api/addpart`, `/api/defect-reports`, `/api/v1/statistics/earnings`, `/api/admin/*` | Parts (:8081) | `parts-secure` (`priority=600`, `auth-forward`) | Защищённые CRUD-операции склада, фото, выручка и массовые операции |
| `/orders/*`, `/admin/orders/*`, `/api/v1/orders/*`, `/api/v1/customers/*`, `/api/v1/monthly-sales` | Orders (:8082) | `auth-forward` (`priority=200`) | Управление заказами и CRM-клиентами |
| `/api/messaging/*`, `/api/v1/messaging/*` | Messaging (:8084) | `auth-forward` | Чаты, реакции, WebSocket, интеграция Drom |
| `GET /uploads/pricelist.xml`, `/pricelist.xml` | Export (:8085) | `export-pricelist-http` (`:80`, `priority=1000`) | Прямая отдача YML прайс-листа для робота Drom без 301-редиректа |
| `/api/export/*` | Export (:8085) | `auth-forward-admin` | Статус очереди выгрузки и ручной запуск экспорта |
| `/docs/*`, `/swagger/*` | Swagger UI (:8080) | TLS + compression | Спецификация `backend/gen/swagger/api.swagger.json` |

---

## Описание микросервисов

### 1. Auth Service (`auth-service/` — HTTP :8083 / gRPC :9083)
- Локальная аутентификация (`bcrypt`) и Google OAuth (`goth`).
- Cookie-сессии и JWT с полем **`token_version`** (миграция `000007_add_user_token_version`): при смене роли, пароля или блокировке версия токена в БД инкрементируется, мгновенно отзывая старые токены/сессии.
- gRPC-сервер (`ValidateSession`, `GetUsers`, `LogActivity`), публикация `seller_renamed` через Outbox → Redis Streams.

### 2. Orders Service (`orders-service/` — HTTP :8082 / gRPC :9082)
- **Трёхмерная статусная модель заказа (`internal/domain/order_methods.go`):**
  - Общий статус сделки `status`: `new` (`red`), `processing` (`brown`), `ready` (`yellow`), `completed` (`green`, `"Выдан / Завершён"`), `cancelled` (`"Отменен"`).
  - Складской WMS-статус `warehouse_status` и финансовый статус `payment_status`.
- **RBAC и защита коммерческих данных (`internal/handler/order_handlers.go`):**
  - Роль `operator` не видит цены позиций, скидки и сумму заказа (`0` в ответе) и не может завершать, отменять или удалять заказы.
- **Двойная гарантия доставки списания (`CompleteOrder` + Outbox):**
  - До коммита завершения выполняется идемпотентный контрольный вызов gRPC `DecreaseQuantity` (`operation_id = create-order-<orderID>-part-<partID>`).
  - В единой транзакции `orders-db` обновляется статус заказа, пишется `sales_history` и событие `order_completed` со списком позиций в `outbox_events`.
  - [`handleOrderCompleted`](internal/outbox/dispatcher.go) перед публикацией в Redis Stream повторно гарантирует списание позиций в `parts-service`; критичные события заказов в Outbox используют бесконечный экспоненциальный backoff (`<= 600s`).
  - При удалении/отмене заказа выполняется идемпотентный возврат остатка (`IncreaseQuantity`) и откат выручки.
- **CRM (`customers`):** нормализация телефона `parseBuyerInfo` к `+7XXXXXXXXXX`, защита от дубликатов (`UNIQUE INDEX idx_customers_unique_phone`, ответ `409 Conflict`).

### 3. Parts Service (`parts-service/` — HTTP :8081 / gRPC :9081)
- **Инвариант `quantity`:** `> 0` в наличии; `== 0` дефектные ведомости (**всегда видны** — условие `quantity >= 0`); `== -1` продано/списано. Нарушение этого инварианта в SQL/ES блокируется AST-анализатором `avtolint` (`partsinvariant`).
- **Идемпотентность остатков и выручки:**
  - Изменения остатков фиксируются в `part_stock_operations` по `operation_id` в одной транзакции с `outbox_events`.
  - Учёт выручки от заказов защищён таблицей `processed_order_earnings` (миграция `000016_add_earnings_idempotency`), исключающей двойное начисление или двойной откат при повторной доставке событий.
- **Keyset-пагинация и фильтры:** `pkg/cursor` (вместо `OFFSET`) + динамический `squirrel` по строгому whitelist столбцов.
- **CQRS (Elasticsearch + Redis ETag):** синхронизация индекса `parts` строго через Transactional Outbox; fallback в PostgreSQL `ILIKE` с триграммами срабатывает только при реальной ошибке ES (`err != nil`), но не при валидных `0 hits`.
- **Массовая обработка дефектовок:** пакетная запись через `pgx.Batch` + `BulkIndexParts`.

### 4. Messaging Service (`messaging-service/` — HTTP :8084 / gRPC :9084)
- Диалоги, текстовые и голосовые сообщения (gRPC streaming), emoji-реакции, WebSocket, интеграция с Drom API.
- Строгая проверка участия пользователя в диалоге и прав администратора на уровне сервиса и транспортного слоя.

### 5. Export Service (`export-service/` — HTTP :8085)
- Не владеет собственной PostgreSQL БД (принцип Database-per-Service): забирает каталог потоком из `parts-service` (`ListPartsForExport`) и реквизиты продавцов из `auth-service` (`GetUsers`).
- Хранит инкрементальный слепок в локальной БД `bbolt` (`/app/uploads/catalog.db`), обновляемый из Redis Streams (`pkg/redisstream` с `XAUTOCLAIM`), а запись итогового `pricelist.xml` выполняет фоновый **`StartXMLFlusher`** (debounced flush с атомарной заменой файла под `errgroup`).
- Подробности формата YML и запрет на передачу VIN/Frame описаны в [DROM_INTEGRATION.md](export-service/DROM_INTEGRATION.md).

---

## Внутренняя архитектура микросервисов (Pragmatic Clean Architecture & DDD)

Однонаправленный поток зависимостей внутри `internal/`:

```
Transport (handler, grpc) ──► Application (service) ──► Domain (domain) ◄── Infrastructure (repository, events, outbox)
```

1. **`internal/domain`:** чистые бизнес-сущности, инварианты и типизированные ошибки. Запрещён импорт `repository`, `service`, `handler`, `grpc`, `gin`, `pgx`, `redis` (контролируется `avtolint` `layerboundary`).
2. **`internal/service`:** оркестрация сценариев, транзакции `pgx.Tx`, межсервисные gRPC-вызовы и запись Outbox-событий.
3. **`internal/repository`:** типобезопасный SQL на базе `sqlc` + `pgx/v5` (и `squirrel` только для сложных каталожных фильтров / whitelist PATCH). Актуальная схема БД описана декларативно в `db/schema/` (для `sqlc` и `pgschema`), инкрементальные миграции генерируются через `make db-diff` в `db/migrations/` и встраиваются через единый `db/embed.go` (`check-schema`).
4. **`internal/handler` и `internal/grpc`:** парсинг DTO, проверка прав (`pkg/authcontext`, `pkg/ginmw`), сериализация ответов без утечки внутренних ошибок БД клиентам.
5. **Lease-based Transactional Outbox (`pkg/outbox`):** короткая транзакция захвата (`locked_until`, `status = 'processing'`) с пробуждением через PostgreSQL `LISTEN/NOTIFY` без удержания `pgx.Tx` поверх внешнего I/O.

---

## Схема баз данных (ключевые таблицы)

```mermaid
erDiagram
    users {
        bigint id PK
        string username
        string email
        string role
        string provider
        bigint token_version
        timestamp created_at
    }
    activity_logs {
        bigint id PK
        bigint user_id FK
        string action
        timestamp created_at
    }
    parts {
        bigint id PK
        bigint seller_id
        string name
        string brand
        string model
        string supplier_code
        integer quantity
        numeric price
        timestamp created_at
        timestamp updated_at
        timestamp deleted_at
    }
    part_stock_operations {
        string operation_id PK
        bigint part_id FK
        string operation_type
        integer amount
        timestamp created_at
    }
    processed_order_earnings {
        bigint order_id PK
        numeric amount
        timestamp created_at
    }
    customers {
        bigint id PK
        string phone UK
        string name
        numeric total_spent
        timestamp created_at
    }
    orders {
        bigint id PK
        bigint customer_id FK
        bigint seller_id
        string status
        string warehouse_status
        string payment_status
        numeric total_amount
        boolean auto_deleted
        timestamp created_at
    }
    order_items {
        bigint id PK
        bigint order_id FK
        bigint part_id
        integer quantity
        numeric price
    }
    outbox_events {
        bigint id PK
        string aggregate_type
        bigint aggregate_id
        string event_type
        jsonb payload
        string status
        integer retry_count
        timestamp locked_until
        timestamp next_retry_at
        timestamp created_at
    }

    users ||--o{ activity_logs : "creates"
    parts ||--o{ part_stock_operations : "tracks"
    orders ||--o| processed_order_earnings : "accounts"
    customers ||--o{ orders : "places"
    orders ||--|{ order_items : "contains"
```

---

## Наблюдаемость и эксплуатация (Observability & Ops)

- **Логи (`pkg/logger` + Promtail + Grafana Loki `:3100`):** структурированный JSON через `slog.*Context(ctx)` с автоматической корреляцией `trace_id` / `span_id`.
- **Трейсинг (`pkg/tracing` + Grafana Tempo 3.0):** экспорт по OTLP gRPC (`tempo:4317`) / HTTP (`:4318`) с инструментированием HTTP (`otelgin`), gRPC (`otelgrpc`), PostgreSQL (`otelpgx`) и Redis (`otelredis`).
- **Метрики и алертинг (`pkg/metrics` + Prometheus `:9090` + Alertmanager `:9093`):** `/metrics` всех сервисов, счётчики Outbox (`avtoplaneta_outbox_*`), Node Exporter (`:9100`), cAdvisor (`:8080`), уведомления в Telegram/Email и готовый provisioning в Grafana (`:3000`).
- **Инструменты проверки и восстановления:**
  - `make check` — структура схем (`check-schema`), документация (`check-docs`), `go vet` + AST-линтер `avtolint`, сборка с `-tags="sonic avx"`, unit-тесты с `-race`.
  - `make reconcile-dry-run` / `make reconcile-apply` — CLI [`backend/tools/reconcile`](tools/reconcile/main.go) для идемпотентной сверки завершённых заказов, остатков в `parts-db`, `processed_order_earnings` и зависших событий `outbox_events`.

---

## Запуск и переменные окружения

### Требования
- **Go 1.27+** (зафиксировано в [`go.work`](../go.work))
- PostgreSQL 16 (Database-per-Service)
- Redis (кэш, сессии, Redis Streams)
- Elasticsearch (опционально для локальной разработки; при `err != nil` работает fallback в PostgreSQL)

### Основные переменные окружения
```bash
DATABASE_URL=postgres://user:pass@localhost:5432/avtoplaneta
AUTH_DATABASE_URL=postgres://user:pass@localhost:5432/avtoplaneta_auth
PARTS_DATABASE_URL=postgres://user:pass@localhost:5432/avtoplaneta_parts
ORDERS_DATABASE_URL=postgres://user:pass@localhost:5432/avtoplaneta_orders
MESSAGING_DATABASE_URL=postgres://user:pass@localhost:5432/avtoplaneta_messaging

REDIS_URL=redis://localhost:6379
ELASTICSEARCH_URL=http://localhost:9200
OTEL_EXPORTER_OTLP_ENDPOINT=tempo:4317
PUBLIC_DOMAIN=avtoplaneta70.ru
NODE_ENV=production
```

---

## Структура Backend и общая библиотека `backend/pkg/*`

```
backend/
├── pkg/                        # Общие инфраструктурные пакеты (DRY)
│   ├── authcontext/            # Парсинг заголовков Traefik ForwardAuth (X-User-*)
│   ├── constants/              # Константы остатков (-1/0), ролей, стримов и событий
│   ├── cursor/                 # Keyset-пагинация: Base64 URL-safe курсоры (time+id / JSON)
│   ├── env/                    # Типизированное чтение env с fallback
│   ├── ginmw/                  # Gin middleware: CORS, RequireAuth, RequireRole
│   ├── grpcclient/             # Клиенты gRPC с keepalive, таймаутами и OTel
│   ├── grpcserver/             # Серверы gRPC с Protovalidate CEL, метриками и health
│   ├── health/                 # /health/live и /health/ready (PostgreSQL, Redis)
│   ├── httpcache/              # ETag / If-None-Match (304 Not Modified)
│   ├── httpserver/             # HTTP-сервер с Graceful Shutdown (errgroup)
│   ├── logger/                 # log/slog с привязкой к OTel trace_id
│   ├── metrics/                # Prometheus метрики Gin + Outbox
│   ├── outbox/                 # Диспетчер Transactional Outbox (lease + LISTEN/NOTIFY)
│   ├── postgres/               # pgxpool + otelpgx + RunInTransaction + StringArray
│   ├── redisclient/            # Redis клиент + otelredis
│   ├── redisstream/            # ConsumerGroupWorker с XAutoClaim (PEL) и DLQ
│   ├── timeutil/               # Форматирование интервалов и числительных (ru)
│   ├── tracing/                # Инициализация OpenTelemetry TracerProvider
│   └── userdirectory/          # Кэширующий gRPC-клиент каталога пользователей
├── tools/
│   ├── avtolint/               # Кастомный AST-анализатор (7 архитектурных проверок)
│   ├── drom-login/             # Интерактивный вход в Drom через видимый браузер (CDP)
│   ├── reconcile/              # CLI сверки заказов, остатков, выручки и outbox
│   └── vehicle-catalog-sync/   # Синхронизация справочника авто с Drom.ru
├── proto/                      # Исходные Protobuf контракты и Buf конфигурация
├── gen/                        # Сгенерированный Go/gRPC/Gateway/Swagger код
├── auth-service/
├── parts-service/
├── orders-service/
├── messaging-service/
├── export-service/
├── template-service/
└── Makefile
```

### Каталог модулей библиотеки `backend/pkg/*`

| Модуль | Назначение |
|---|---|
| `pkg/logger` | Единый `log/slog` с JSON/текстом и автоматической связкой `trace_id`/`span_id` |
| `pkg/metrics` | Prometheus middleware (`c.FullPath()`), `/metrics` и `NewOutboxMetrics` |
| `pkg/outbox` | Lease-диспетчер Transactional Outbox (`LISTEN/NOTIFY`, поллинг, backoff) |
| `pkg/ginmw` | CORS, `RequireAuth`, `RequireRole`, `RespondOK`/`RespondError` |
| `pkg/constants` | Константы ролей, остатков (`PartQuantitySold = -1`), стримов и событий |
| `pkg/cursor` | Безопасные курсоры для keyset-пагинации (`EncodeTimeID`/`DecodeTimeID`) |
| `pkg/redisstream` | `ConsumerGroupWorker` с восстановлением зависших сообщений из PEL (`XAutoClaim`) и DLQ |
| `pkg/grpcclient` | Клиентский gRPC транспорт с keepalive, таймаутами и OTel интерцепторами |
| `pkg/grpcserver` | Серверный gRPC каркас с `protovalidate` (CEL), `grpc.health.v1` и метриками |
| `pkg/httpcache` | Условное кэширование `ETag` / `If-None-Match` (`304 Not Modified`) |
| `pkg/httpserver` | Graceful Shutdown HTTP-сервера Gin |
| `pkg/authcontext` | Чтение доверенных заголовков `X-User-*` из ForwardAuth |
| `pkg/postgres` | `*pgxpool.Pool` с `otelpgx` и транзакционным раннером `RunInTransaction` |
| `pkg/redisclient` | `*redis.Client` с `otelredis` |
| `pkg/tracing` | OpenTelemetry OTLP экспорт в Grafana Tempo |
| `pkg/userdirectory` | Кэширующий gRPC-справочник пользователей из `auth-service` |
| `pkg/health` | Liveness (`/health/live`) и Readiness (`/health/ready`) пробы |
| `pkg/env` | Типизированное чтение переменных окружения |
| `pkg/timeutil` | Локализованное форматирование времени и склонений на русском |

### Каталог CLI-утилит `backend/tools/*`

| Инструмент | Назначение |
|---|---|
| `tools/avtolint` | 7 AST-анализаторов (`contextloss`, `layerboundary`, `partsinvariant`, `noplainprint`, `untrackedgo`, `bigintparse`, `rawmapupdate`), запускается в `make vet` и `.githooks/pre-commit` |
| `tools/drom-login` | Интерактивный вход в Drom.ru через видимый браузер (CDP) с сохранением `drom_session.json` и загрузкой на сервер (`make drom-login`) |
| `tools/reconcile` | Идемпотентная сверка завершённых заказов, списаний `part_stock_operations`, `processed_order_earnings` и зависших `outbox_events` (`make reconcile-dry-run` / `make reconcile-apply`) |
| `tools/vehicle-catalog-sync` | Обновление `parts-service/vehicles/vehicles.json` из каталога Drom (`make vehicle-catalog`) |
