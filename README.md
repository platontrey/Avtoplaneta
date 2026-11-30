# Avtoplaneta - Система управления автозапчастями

## О проекте

Avtoplaneta - это комплексная система управления инвентарем автозапчастей, разработанная с использованием современных технологий. Система включает веб-приложение, мобильное приложение и микросервисную backend архитектуру для эффективного управления запасами, заказами и пользователями.

## 🏛️ Архитектура проекта и сетевая модель

Система спроектирована по стандартам промышленной микросервисной архитектуры с жестким разделением на **два сетевых контура**:

```
                       ВНЕШНИЙ КОНТУР (Интернет / LAN / Клиенты)
   React (Web SPA)     Flutter (Mobile)      Drom.ru (Робот)      Prometheus / OTLP
        │                     │                     │                      │
        │ HTTPS/JSON          │ HTTPS/JSON          │ GET /pricelist.xml   │ /metrics, :4317
        ▼                     ▼                     ▼                      ▼
┌────────────────────────────────────────────────────────────────────────────────────────┐
│                      Traefik 3.x Edge API Gateway (Порты :80, :443)                    │
│  • TLS Termination (Let's Encrypt / LAN)       • Method + Priority Routing (500 / 600) │
│  • ForwardAuth (/auth/verify в auth-service)   • Rate Limiting (100 req/min)           │
│  • Response Compression (Brotli & Gzip)        • Security Headers (HSTS, XSS, Frame)   │
└─────────────────────────────────────────┬──────────────────────────────────────────────┘
                                          │ HTTP / JSON / Multipart / WebSocket
                                          ▼
┌────────────────────────────────────────────────────────────────────────────────────────┐
│                   ФАСАДНЫЕ HTTP-СЕРВЕРЫ МИКРОСЕРВИСОВ (Порты 8081–8085)                 │
│  auth (:8083)  parts (:8081)  orders (:8082)  messaging (:8084)  export (:8085)        │
└───────────────────────────────┬─────────────────────────┬──────────────────────────────┘
                                │                         │
════════════════════════════════╪═════════════════════════╪═══════════════════════════════
                                │                         │
                                ▼                         ▼
┌────────────────────────────────────────────────────────────────────────────────────────┐
│               ВНУТРЕННИЙ МЕЖСЕРВИСНЫЙ КОНТУР (gRPC HTTP/2, Порты 9081–9084)            │
│  • 100% прямое межсервисное общение без посредников     • Строгие контракты Protobuf   │
│  • Мультиплексирование потоков в одном TCP-соединении   • gRPC Streaming данных        │
└────────────────────────────────────────────────────────────────────────────────────────┘
```

### Основные компоненты:

#### 🖥️ Frontend (Веб-приложение)
- **Стек**: React 19, TypeScript, Vite, Tailwind CSS v4, Nginx (Brotli & Gzip)
- **Расположение**: `frontend/` (документация: [frontend/README.md](frontend/README.md))

#### 📱 Mobile App (iOS / Android)
- **Стек**: Flutter, Dart, Android SDK, iOS SDK
- **Расположение**: `AvtoplanetaApp/` (документация: [AvtoplanetaApp/README.md](AvtoplanetaApp/README.md))

#### 🔧 Backend (Микросервисы на Go)
- **Служебный шлюз Traefik** (HTTP :80, HTTPS :443) — единый Edge API Gateway, TLS-терминация, централизованная аутентификация через ForwardAuth (`/auth/verify`, `/auth/verify-admin`), метод-зависимые роутеры (`GET/HEAD` public vs secure) для внешнего домена (`avtoplaneta70.ru`) и LAN-адресов.
- **Auth Service** (HTTP :8083, gRPC :9083) — аутентификация, ForwardAuth верификация сессий (<1 мс), роли (`admin`, `manager`, `operator`), отзыв токенов через `token_version`, gRPC `ValidateSession` / `GetUsers`.
- **Parts Service** (HTTP :8081, gRPC :9081) — складской инвентарь, keyset-пагинация (`pkg/cursor`), загрузка фото, шаблоны каталога (`catalog.json`), CQRS с Elasticsearch, Transactional Outbox (lease-механизм), идемпотентный учёт выручки (`processed_order_earnings`).
- **Orders Service** (HTTP :8082, gRPC :9082) — оформление заказов (3-мерные статусы, ролевые представления, маскирование цен для `operator`), клиентская база с нормализацией телефонов, двойная гарантия списания остатков (`CompleteOrder` sync gRPC + Outbox с бесконечным backoff).
- **Messaging Service** (HTTP :8084, gRPC :9084) — чаты, WebSocket/polling сообщения, реакции, интеграция с Drom API, проверка участия в диалоге и RBAC.
- **Export Service** (HTTP :8085) — генерация и отдача XML-каталогов для классифайдов (Drom.ru) с инкрементальным слепком на базе `bbolt`, буферизованным `StartXMLFlusher` и фоновой очередью Redis Streams.

---

## 🧩 Ключевые архитектурные паттерны

> Полный реестр принятых архитектурных решений и паттернов ведётся в журнале [docs/DECISIONS.md](docs/DECISIONS.md).

1. **Edge API Gateway & ForwardAuth (Traefik):**
   - Ни один микросервис не выставлен в интернет напрямую (порты закрыты внутри `avtoplaneta_network`).
   - Публичная витрина `parts-public` ограничена `Method(GET, HEAD)` (`priority=500`), а защищённые операции (`/api/addpart`, `/api/updatepart`, `/api/v1/statistics/earnings`, `/orders/*`, `/admin/*`) защищены `auth-forward@file` / `auth-forward-admin@file` (`priority=600`) как на основном домене, так и на LAN-адресах. Traefik пробрасывает доверенные заголовки `X-User-ID`, `X-User-Role`, `X-User-Name`, `X-User-Email`.
2. **Двухконтурная модель коммуникации (HTTP/REST + gRPC HTTP/2):**
   - **Фасадный контур (HTTP/REST):** Gin (`pkg/httpserver`) для внешних клиентов — React, Flutter, робота Drom.ru (`GET /uploads/pricelist.xml`) и multipart-загрузок фото/Excel.
   - **Межсервисный контур (gRPC HTTP/2):** общение `service ↔ service` на 100% выполняется по gRPC (`backend/proto/`), с `int64` PK/FK (`Bigint Standard`), конвертерами `ToProto()` / `FromProto()` и валидацией `protovalidate` CEL.
3. **Изоляция данных: Database-per-Service:**
   - Каждый сервис владеет своей БД (`AUTH_DATABASE_URL`, `PARTS_DATABASE_URL`, `ORDERS_DATABASE_URL`, `MESSAGING_DATABASE_URL` с fallback на `DATABASE_URL`).
4. **Lease-based Transactional Outbox Pattern (No Dual-Write):**
   - Изменение сущности и запись в `outbox_events` выполняются строго в одной `pgx.Tx`, а захват событий диспетчером `pkg/outbox` идёт через короткую транзакцию lease/claim без удержания `pgx.Tx` поверх внешнего I/O. Пробуждение через PostgreSQL `LISTEN/NOTIFY`.
5. **CQRS (PostgreSQL + Elasticsearch + Redis ETag):**
   - PostgreSQL — единственный Source of Truth; Elasticsearch — поисковая проекция (`quantity >= 0`) с автоматическим fallback в PostgreSQL (`ILIKE`) исключительно при ошибке ES (`err != nil`). Redis + `pkg/httpcache` обеспечивают ETag / `304 Not Modified`.
6. **Асинхронные события (Redis Streams Consumer Groups):**
   - Доставка At-Least-Once с авто-восстановлением зависших сообщений из PEL (`XAutoClaim`) и отправкой битых сообщений в DLQ через `pkg/redisstream`.
7. **Инкрементальный слепок `bbolt` и `StartXMLFlusher`:**
   - `export-service` обновляет записи в локальном `bbolt` (`/app/uploads/catalog.db`) по событиям Redis Streams и периодически/по дебаунсу сбрасывает `pricelist.xml` без нагрузки на БД.
8. **Гарантированное списание и идемпотентность (Stock & Earnings):**
   - Списание остатков фиксируется в `part_stock_operations` по `operation_id`. При `CompleteOrder` действует синхронный контрольный вызов gRPC + резервное доведение через Outbox с бесконечным backoff (`<= 600s`). Выручка в `parts-service` защищена таблицей `processed_order_earnings`.
9. **Прагматичная чистая архитектура + AST Quality Gate (`avtolint`):**
   - Слои `internal/{domain,repository,service,handler,grpc}` + общая библиотека [`backend/pkg/`](backend/pkg/README.md) (включая `pkg/cursor` для keyset-пагинации). Нарушения слоёв и инвариантов блокируются кастомным AST-анализатором `backend/tools/avtolint`.
10. **Сквозная наблюдаемость (Observability Stack):**
    - OpenTelemetry → **Grafana Tempo 3.0** (`:4317/:4318`), структурированные логи `log/slog` → **Promtail + Loki** (`:3100`), метрики → **Prometheus** (`:9090`) + **Alertmanager** (`:9093`) + **Node Exporter** + **cAdvisor** + **Grafana** (`:3000`).

---

## 📦 Инвентарь и статус количества (`quantity`)

В системе действует строгий доменный инвариант семантики поля `quantity`:
- `quantity > 0`: Запчасти в наличии на складе.
- `quantity == 0`: Дефектные ведомости или спецпозиции. Они **ОБЯЗАНЫ ОСТАВАТЬСЯ ВИДИМЫМИ** в поиске, UI и XML-выгрузках (фильтр: `WHERE quantity >= 0`).
- `quantity == -1`: Полностью списанные и проданные через `orders-service` детали. Маркер сокрытия из активной выдачи с сохранением историчности.

## Основные возможности

### 👥 Управление пользователями и безопасность
- Ролевая система: `admin`, `manager`, `operator`.
- Локальная аутентификация и Google OAuth, сессии/JWT с мгновенным отзывом через `token_version`.
- Детальная документация ролей: [operator-instructions.md](operator-instructions.md), [manager-instructions.md](manager-instructions.md) и портал `/readme`.

### 🔧 Управление запчастями и экспорт
- CRUD автозапчастей, параллельная загрузка фото, полнотекстовый поиск Elasticsearch, дефектные ведомости (`catalog.json`), справочник авто (`tools/vehicle-catalog-sync`).
- Потоковая генерация XML-прайса Drom.ru в `export-service` ([DROM_INTEGRATION.md](backend/export-service/DROM_INTEGRATION.md)).

### 📋 Управление заказами и CRM
- Трёхмерная статусная модель заказа (`status`: `new`/`processing`/`ready`/`completed`/`cancelled` + `warehouse_status` + `payment_status`), подробно в [ORDERS_BUSINESS_LOGIC.md](ORDERS_BUSINESS_LOGIC.md).
- Ролевое разделение экранов и серверное скрытие коммерческих полей для `operator`.
- CRM-клиенты с нормализацией телефонов `+7XXXXXXXXXX` и уникальным индексом (`409 Conflict`).
- Автоматическое идемпотентное списание запчастей и утилита сверки расхождений `backend/tools/reconcile`.

---

## Быстрый старт

### Требования
- Docker и Docker Compose v2 (`docker compose`) — рекомендуемый способ.
- Для локальной разработки без контейнеров: **Go 1.27+**, **Node.js 22+**, Flutter 3.x+, PostgreSQL 16, Redis, Elasticsearch.

### Настройка локальных Git hooks
```bash
cd backend
make setup-hooks   # Подключает .githooks/pre-commit (proto/swagger, check-migrations, check-docs, go vet, avtolint, tsc)
```

### Запуск с Docker Compose
```bash
cp .env.docker.example .env
# Запустите весь контур (Traefik, микросервисы, PostgreSQL, Redis, ES, Prometheus/Grafana/Tempo/Loki)
docker compose up -d --build
```

### Локальная разработка (Backend & Frontend)

```bash
# Backend: генерация proto, проверка качества и запуск
cd backend
make proto         # Генерация Go-кода и api.swagger.json (требуется buf)
make deps          # Загрузка Go-зависимостей всех сервисов, pkg и tools
make check         # Полная проверка: check-migrations + check-docs + go vet + avtolint + build-services + test (-race)
make start-dev     # Локальный запуск сервисов
```

```bash
# Frontend (Web SPA)
cd frontend
npm ci --legacy-peer-deps
npm run dev
```

---

## Сверка и восстановление БД (`backend/tools/reconcile`)

Для проверки и идемпотентного устранения расхождений между завершёнными заказами, остатками, `processed_order_earnings` и зависшими `outbox_events`:
```bash
cd backend
ORDERS_DATABASE_URL="postgres://..." \
PARTS_DATABASE_URL="postgres://..." \
AUTH_DATABASE_URL="postgres://..." \
make reconcile-dry-run    # Отчёт без изменений в БД

make reconcile-apply      # Применение списаний, backfill processed_order_earnings и сброс зависшего outbox
```

---

## API и проектная документация

- **Журнал архитектурных решений (ADR):** [docs/DECISIONS.md](docs/DECISIONS.md)
- **Архитектура Backend:** [backend/ARCHITECTURE.md](backend/ARCHITECTURE.md)
- **Общая библиотека `backend/pkg`:** [backend/pkg/README.md](backend/pkg/README.md)
- **Бизнес-логика заказов:** [ORDERS_BUSINESS_LOGIC.md](ORDERS_BUSINESS_LOGIC.md)
- **Traefik и маршрутизация:** [TRAEFIK-README.md](TRAEFIK-README.md)
- **Мониторинг и наблюдаемость:** [MONITORING-README.md](MONITORING-README.md)
- **Интеграция Drom XML:** [backend/export-service/DROM_INTEGRATION.md](backend/export-service/DROM_INTEGRATION.md)
- **Интерактивный центр документации в Web UI:** маршрут `/readme` (автосинхронизация через `frontend/scripts/sync-docs.js`)
- **Swagger UI & OpenAPI v2:** `/docs`, `/swagger` или `cd backend && make swagger-ui` (`backend/gen/swagger/api.swagger.json`)

---

## Структура проекта

```
avtoplaneta/
├── backend/
│   ├── pkg/                  # Общая библиотека (logger, postgres, outbox, redisstream, cursor, metrics, ...)
│   ├── proto/                # Protobuf контракты (.proto) и правила Buf/Protovalidate
│   ├── gen/                  # Сгенерированный Go-код и swagger/api.swagger.json
│   ├── tools/
│   │   ├── avtolint/         # Кастомный AST-анализатор инвариантов (7 проверок)
│   │   ├── reconcile/        # CLI-утилита сверки заказов, остатков, выручки и outbox
│   │   └── vehicle-catalog-sync/ # Синхронизация каталога марок/моделей
│   ├── auth-service/         # Аутентификация, сессии, token_version, RBAC
│   ├── parts-service/        # Склад, каталог, дефектовки, фото, Elasticsearch, выручка
│   ├── orders-service/       # Заказы (3D-статусы), клиенты CRM, гарантированное списание
│   ├── messaging-service/    # Чаты, WebSocket, Drom API
│   ├── export-service/       # YML/XML фид Drom.ru на базе bbolt + StartXMLFlusher
│   ├── template-service/     # Эталонный шаблон нового микросервиса (make new-service)
│   ├── Makefile              # proto, check, vet, build-services, test, check-docs, reconcile-*
│   └── ARCHITECTURE.md       # Подробная архитектура бэкенда
├── docs/
│   └── DECISIONS.md          # Журнал архитектурных решений и паттернов (ADR)
├── frontend/                 # React 19 + TypeScript + Vite SPA
├── AvtoplanetaApp/           # Мобильное приложение (Flutter)
├── scripts/                  # Утилиты миграции, бэкапов и проверки документации (check_docs.sh)
├── docker-compose.yml        # Traefik, микросервисы, БД и стек наблюдаемости
├── TRAEFIK-README.md         # Руководство по Traefik и ForwardAuth
├── MONITORING-README.md      # Руководство по Prometheus/Grafana/Tempo/Loki/Alertmanager
└── ORDERS_BUSINESS_LOGIC.md  # Бизнес-логика и регламент заказов
```

## Тестирование и Quality Gate

```bash
# Полная проверка бэкенда (миграции + документация + go vet + avtolint + сборка + -race тесты)
cd backend && make check

# Фронтенд (синхронизация доков + eslint + vitest + tsc/vite build)
cd frontend && npm run lint && npm run test && npm run build
```

## Лицензия

Copyright (c) 2025-2026 Avtoplaneta. Все права защищены.
