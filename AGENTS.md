# Архитектурные правила и протокол разработки Avtoplaneta (AGENTS.md)

Главный источник инженерных стандартов проекта **Avtoplaneta** (Go, PostgreSQL, Redis Streams, Elasticsearch, gRPC, Traefik, React, Flutter). Обязателен для всех разработчиков и ИИ-ассистентов.

---

## 1. Архитектурная матрица выбора инструментов (Senior Default Matrix)

| Класс задачи | Стандартное решение (Default) | Ограничения и контракт |
| :--- | :--- | :--- |
| **Параллелизм внутри процесса** | `errgroup.WithContext` + семафор на `chan struct{}` | Локально для памяти процесса; передача `ctx` обязательна; запрещены голые `go func()` без `errgroup`/graceful shutdown; семафоры обязаны учитывать `<-ctx.Done()`. |
| **Синхронный вызов `service ↔ service`** | **gRPC HTTP/2 (Protobuf)** | Необходима сильная согласованность (Strong Consistency). Идентификаторы строго `int64` (Bigint Standard), конвертеры `ToProto()` / `FromProto()`, безопасные геттеры `.Get...()`, явный таймаут `context.WithTimeout`, идемпотентный `operation_id`. |
| **Асинхронные события между сервисами** | **Redis Streams** (Consumer Groups) | Слабая связанность (Eventual Consistency). Гарантия At-Least-Once (`XREADGROUP`, `XACK`), фоновое авто-восстановление зависших сообщений из PEL (`XAutoClaim`) через `pkg/redisstream`, `XAck` только после успешного DLQ. |
| **Синхронизация БД с ES/Redis (No Dual-Write)** | **Transactional Outbox Pattern** | Запись сущности и события в `outbox_events` строго в одной `pgx.Tx`; ошибка записи в outbox обязана откатывать транзакцию. Мгновенное пробуждение через PostgreSQL `LISTEN/NOTIFY` (`backend/pkg/outbox/dispatcher.go`). Не удерживать `pgx.Tx` / `FOR UPDATE SKIP LOCKED` поверх внешнего сетевого I/O (использовать короткую транзакцию claim/lease). |
| **Полнотекстовый поиск, опечатки, морфология** | **Elasticsearch** (CQRS Read Model) | Русский стеммер, синонимы `synonyms.txt`. PostgreSQL — единственный Source of Truth. Graceful Fallback на PostgreSQL (`ILIKE`) срабатывает **только при ошибке ES (`err != nil`)**, но не при валидных `0 hits`. |
| **Хранение состояния и транзакции** | **PostgreSQL 16** (`Database-per-Service`) | Пул `*pgxpool.Pool` (`pkg/postgres`), компилируемый SQL (`sqlc` — 90% операций), динамический SQL (`squirrel` — только фильтры каталога 30+ полей и типизированные/whitelist PATCH). Запрещены ORM. |
| **Кэш витрины** | **Redis + ETag / `If-None-Match`** | Сброс ключей `parts:inventory` и `parts:statistics` через Outbox **после коммита БД** (запрещено сбрасывать кэш до записи в БД). Моментальный ответ `304 Not Modified` через `pkg/httpcache`. |

---

## 2. Протокол согласования: Агент обязан спрашивать пользователя

Агент **не принимает архитектурных решений молча**. 

### 2.1. Триггеры обязательной остановки (Stop & Ask):
1. **Выбор транспорта/исполнения:** gRPC vs Redis Streams vs фоновый воркер Outbox vs горутины в процессе.
2. **Изменения схемы БД (DDL):** новые таблицы, внешние ключи, составные индексы, добавление колонок с дефолтами, смена типов/статусов.
3. **Моделирование данных и поиск:** добавление полей в поисковый индекс Elasticsearch, изменение анализаторов текста.
4. **Контракты API:** изменение сигнатур Protobuf RPC, удаление полей в `.proto`, ломающие изменения REST эндпоинтов.
5. **Стратегия отказоустойчивости:** поведение при отказе внешнего сервиса (падать с ошибкой, возвращать деградированные данные, fallback в БД).
6. **Обнаружение антипаттернов и несоответствия стандартам (Architectural Drift & Legacy):** При обнаружении в кодовой базе несоответствия архитектурным стандартам Avtoplaneta (самописный сырой SQL вместо `sqlc`/`squirrel`, одиночные `INSERT`/`UPDATE` в цикле вместо `pgx.Batch`, дублирование общей инфраструктуры вместо пакетов `backend/pkg/*`, презентационные поля или структуры веб-запросов внутри `internal/domain`, мертвый код) — агент **ОБЯЗАН немедленно сообщить об этом пользователю**, зафиксировать технический долг и предложить план исправления. Категорически запрещено молча продолжать разработку поверх дефектных паттернов или копировать их.

### 2.2. Обязательный формат вопроса:
> ### 🛑 Архитектурная развилка: [Название задачи]
> **Контекст:** [Краткая суть развилки]  
> **Вариант 1 (Рекомендуемый):** [Суть решения, транзакционность, надежность]  
> **Вариант 2 (Альтернативный):** [Компромиссы, почему уступает первому]  
> **Вопрос к разработчику:** [Конкретный вопрос на подтверждение]

---

## 3. Стандарты базы данных (PostgreSQL, sqlc, pgx/v5)

Изоляция: **Database-per-Service** (`AUTH_DATABASE_URL`, `PARTS_DATABASE_URL`, `ORDERS_DATABASE_URL`, `MESSAGING_DATABASE_URL` с fallback на `DATABASE_URL`). Прямой доступ к чужим БД запрещен.

### 3.1. Декларативная схема (Source of Truth) и миграции
- **Source of Truth — `backend/<service>/db/schema/`:** актуальная структура таблиц (`tables/*.sql`), функций/триггеров (`functions/*.sql`), последовательностей (`sequences/*.sql`) и корневой точки входа `main.sql` хранится декларативно. `sqlc.yaml` читает `schema: "db/schema/tables/"`.
- **Единый `//go:embed` (`db/embed.go`):** каждый сервис с БД экспортирует `db.MigrationsFS` (`//go:embed migrations/*.up.sql`) из пакета `db`. Дублировать миграции в `internal/repository/migrations/` **запрещено** (проверяется `make check-schema`).
- **Инкрементальные миграции для деплоя (`db/migrations/`):** после изменения `db/schema/` генерировать файл `0000XX_name.up.sql` через `cd backend && make db-diff SVC=<service> NAME=<name>` (на базе `pgschema`) и проверять в сгенерированном SQL:
  1. `RENAME COLUMN/TABLE` (diff-инструмент по умолчанию может сгенерировать `DROP` + `ADD`).
  2. Параметры хранения `WITH (fillfactor = 85, autovacuum_*)` — `pgschema` их не диффает, поэтому при изменении их добавляют в `db/migrations/` явно.
  3. Data-backfill'ы (`UPDATE` до `NOT NULL` / `UNIQUE`) и транзакционность (`postgres.RunMigrations` выполняет миграцию внутри `pgx.Tx`, поэтому `CONCURRENTLY` в автомиграциях запрещён).
- Именование: `0000XX_name.up.sql` и `0000XX_name.down.sql` (6 цифр, идемпотентность `IF NOT EXISTS` / `IF EXISTS`). Проверка консистентности: `make db-schema-check`.

### 3.2. Архитектура SQL слоя и sqlc
- Запрещен монолитный `queries.sql`. Файлы декомпозируются по субдоменам в `db/queries/`: `<entity>_crud.sql`, `<entity>_stock.sql`, `<entity>_batches.sql`, `<entity>_stats.sql`, `outbox.sql`.
- **Запрещены вложенные подзапросы** `FROM (SELECT ...)`. Использовать Common Table Expressions (**CTE**, `WITH ... AS`).
- Использовать именованные аргументы: `sqlc.arg(name)` или `sqlc.narg(name)`. Позиционные `$1, $2` запрещены.
- **Запрещён ручной `Scan` для `sqlc` запросов с `RETURNING *`:** в `pgx.Batch` и при чтении строк запрещено завязываться на неявный физический порядок колонок таблицы через `RETURNING *` + ручной `.Scan(...)`. Использовать явный список возвращаемых колонок либо `sqlc` `:batchone`/`:batchexec`.
- **Сохранение цепочки ошибок БД:** при маппинге `pgx.ErrNoRows` и иных sentinel-ошибок БД обязательно сохранять оборачивание `%w` или возвращать типизированную доменную ошибку, сохраняющую `errors.Is`.
- После правок в `.sql`: выполнить `cd backend/<service> && sqlc generate`.

### 3.3. Разделение sqlc vs squirrel vs pgx/v5
- **`pgx/v5` (`*pgxpool.Pool`):** Фундамент. Сетевой wire protocol, пул соединений, транзакции `pgx.Tx`, пакетные вставки `pgx.Batch`, `LISTEN/NOTIFY`.
- **`sqlc` (90% всех операций — Default):** Статический типизированный SQL. Нулевой рантайм-оверхед, автогенерация Go-структур.
- **`squirrel` (10% операций — Динамический SQL):** Применяется **строго для динамических фильтров** каталога с 30+ параметрами (`GetPartsWithFilters`) и PATCH-апдейтов. Защищает оптимизатор PostgreSQL от деградации в Seq Scan при 40 условиях `($1 IS NULL OR col = $1)`.
- **Запрет произвольных `map[string]any` в SQL `UPDATE`:** для `squirrel.Update` разрешены только типизированные структуры/литералы имён колонок либо строгий `whitelist` допустимых столбцов; передача произвольных ключей из входной карты напрямую в `.Set(key, val)` запрещена.

### 3.4. Индексирование, Constraints и производительность
1. **Каждый Foreign Key ОБЯЗАН иметь B-Tree индекс:** PostgreSQL не индексирует FK автоматически; отсутствие индекса блокирует дочернюю таблицу при DELETE/UPDATE родителя.
2. **Частичные индексы (`WHERE ...`):**
   - Для очередей Outbox: `CREATE INDEX idx_outbox_pending ON outbox_events(status, created_at) WHERE status = 'pending';`
   - Для мягкого удаления: `WHERE deleted_at IS NULL;`
   - Для ETag: `ON parts(updated_at DESC) WHERE deleted_at IS NULL;`
   - Для нулевых остатков: `WHERE quantity = 0 AND to_delete_at IS NULL AND deleted_at IS NULL;`
3. **Составные индексы:** Правило левого префикса: сначала равенство (`=`), затем диапазоны (`>`, `<`) и сортировка (`ORDER BY`).
4. **Покрывающие индексы (`INCLUDE`):** Для выполнения Index-Only Scan без чтения Heap с диска.
5. **Функциональные индексы:** `LOWER(TRIM(email))`, `TRIM(phone)`, `BTRIM(supplier_code)` исключают Seq Scan при сравнении нормализованных строк.
6. **GIN-индексы:** Для массивов (`photos TEXT[]`) и JSONB.
7. **Constraints:** Бизнес-инварианты фиксируются в БД: `CHECK (quantity >= -1)`, `CHECK (price >= 0)`.
8. **Пагинация:** Keyset pagination `WHERE (created_at, id) < (arg, arg) ORDER BY created_at DESC, id DESC LIMIT n;` вместо антипаттерна `OFFSET`.
9. **Пакетная запись:** Массовые вставки (включая запись нескольких событий Outbox) выполнять строго через `pgx.Batch`, одиночные `INSERT` в цикле запрещены.
10. **Атомарность инкрементов:** Накопительные показатели (например, `total_amount`) обновляются атомарно в SQL (`SET col = col + delta`), без read-modify-write через память процесса.

### 3.5. Архитектурный стандарт проектирования DDL и таблиц (Senior Schema Design)
Каждая новая миграция и таблица обязана сразу проектироваться по правилам высокой производительности:
1. **Выравнивание колонок (Tuple Alignment & Zero-Padding):**
   Порядок полей в `CREATE TABLE` обязан строго следовать правилу «От больших фиксированных типов к переменным»:
   - **8 байт:** `BIGINT`, `BIGSERIAL`, `TIMESTAMPTZ`, `DOUBLE PRECISION`
   - **4 байта:** `INTEGER`, `DATE`
   - **2 байта:** `SMALLINT`
   - **1 байт:** `BOOLEAN`, `CHAR(1)`
   - **Переменная длина (Varlena) строго в самом конце:** `VARCHAR`, `TEXT`, `JSONB`, массивы `BIGINT[]`, `TSVECTOR`.
   - **Строгий запрет:** Не ставить 1- или 4-байтовые колонки перед 8-байтовыми (это рождает от 4 до 7 байт пустого паддинга в каждой строке). Не ставить фиксированные поля после полей переменной длины (теряется быстрый O(1) доступ к атрибутам без разбора TOAST-заголовков).
2. **HOT (Heap-Only Tuples) Updates и `fillfactor`:**
   Для таблиц с регулярными обновлениями (счетчики, статусы, прочтение сообщений `read_by`, онлайн-статус `user_status`, Outbox очереди) обязательно задавать параметр хранения:
   `WITH (fillfactor = 85);`
   Это резервирует 15% места на дисковой странице, позволяя PostgreSQL обновлять строки внутри той же страницы памяти **без модификации B-Tree и GIN индексов** (нулевой Index Bloat).
3. **Курсорная пагинация (Keyset) и запрет неограниченных выборок:**
   Категорически запрещены запросы списков вида `SELECT * FROM ... WHERE ...` без `LIMIT`. Пагинация проектируется строго по курсору `WHERE (created_at, id) < ($cursor_time, $cursor_id) ORDER BY created_at DESC, id DESC LIMIT $limit;`. Использование `OFFSET` на больших объемах данных запрещено.
4. **Поиск по подстроке через триграммы (`pg_trgm`):**
   Если бизнес-логика требует подстрочного поиска (`ILIKE '%...%'`), колонка обязана быть покрыта триграммным GIN-индексом:
   `CREATE INDEX idx_<table>_<col>_trgm ON <table> USING GIN (<col> gin_trgm_ops);`
   Голые `ILIKE` без индексации триграмм запрещены (деградация в Seq Scan).
5. **BRIN-индексы для временных рядов и логов (Append-Only):**
   Для массивных журнальных таблиц (`user_activity_logs`, `sales_history`) с монотонно растущим временем вместо тяжелого B-Tree индекса использовать BRIN:
   `CREATE INDEX idx_<table>_created_at_brin ON <table> USING BRIN (created_at);`
   Экономит до 99% оперативной памяти и дискового пространства индекса.
6. **Тюнинг автовакуума для очередей (Storage Parameters):**
   Для таблиц высокой оборачиваемости (Transactional Outbox) обязательно переопределять порог автовакуума, не дожидаясь раздувания таблицы:
   `ALTER TABLE outbox_events SET (autovacuum_vacuum_threshold = 100, autovacuum_vacuum_scale_factor = 0.01);`
7. **Декларативное партиционирование (Partitioning by Range):**
   Для тяжелых исторических данных и логов использовать `PARTITION BY RANGE (created_at)`, чтобы архивация и удаление старых данных производились мгновенно через `DROP TABLE partition_...` без блокировок и деградации производительности.

### 3.6. Шаблон и генерация новых сервисов (`make new-service`)
- Эталонный сервис находится в `backend/template-service` (многоэтапный `Dockerfile` с кэш-моунтами и тегами `-tags="sonic avx"`, `sqlc.yaml`, раннер миграций, graceful shutdown, health/metrics).
- Команда создания: `cd backend && make new-service NAME=<name> PORT=<port> GRPC_PORT=<grpc_port>`.
- **Сборка с поддержкой Sonic SIMD:** Все микросервисы (`Dockerfile`, `Makefile` команды `build-services`, `build-binaries`, `start-dev`) обязаны компилироваться со строгими флагами `-tags="sonic avx"`. Это активирует аппаратное ускорение сериализации/десериализации JSON в Gin/Sonic через векторные инструкции процессора AVX.

---

## 4. Elasticsearch и CQRS

1. **PostgreSQL — единственный Source of Truth.** Elasticsearch — денормализованная поисковая проекция (CQRS Read Model).
2. **Синхронизация:** Исключительно через Transactional Outbox. Прямой Dual-Write из HTTP/gRPC хэндлеров и сервисов категорически запрещен.
3. **Защита индекса при старте:** Запрещено удалять и пересоздавать рабочий индекс Elasticsearch при обычном запуске сервиса; переиндексация выполняется явной командой/флагом.
4. **Отказоустойчивость (Graceful Fallback):** При недоступности Elasticsearch (исключительно при реальной ошибке `err != nil`, но не при `0 hits`) сервис логирует `Warn` и автоматически переключается на fallback-поиск через PostgreSQL (`ILIKE`), не завершая работу аварийно.
5. **Поисковые фильтры:** В любых поисковых запросах деталей обязателен фильтр `quantity >= 0`.

---

## 5. Архитектура сервисов (Pragmatic Clean Architecture & DDD в Go)

### 5.1. Слоистая структура (`internal/`)
Однонаправленный поток зависимостей:
`Transport (handler, grpc) ──► Application (service) ──► Domain (domain) ◄── Infrastructure (repository, outbox)`
- **`internal/domain` (Ядро бизнеса):** Чистые бизнес-сущности, методы инвариантов, ошибки. Не импортирует другие внутренние пакеты.
- **`internal/repository` (Инфраструктура БД):** Работа с базой через `sqlc` + `squirrel` + `pgx/v5`.
- **`internal/service` (Прикладной слой):** Оркестрация сценариев, транзакции, вызовы gRPC-клиентов, запись Outbox-событий.
- **`internal/handler` и `internal/grpc` (Первичные адаптеры):** Прием внешних запросов, парсинг DTO, валидация.

### 5.2. Богатая доменная модель (Rich Domain Model) vs DTO
- Бизнес-правила и валидации инкапсулируются в методах самих сущностей в `domain` (чистые юнит-тесты без моков БД).
- Запрещено засорять `domain` форматированными строками представления (`CreatedAtFormatted`, `TimeAgo`) или запросами фронтенда (`CreateOrderRequest`). DTO принадлежат слою `handler`.
- Запрещен «маппинг ради маппинга»: в Go модели `sqlc` маппятся напрямую в `domain`, без промежуточных пустых слоев.

### 5.3. Реестр общей библиотеки `backend/pkg/*` (Обязательное переиспользование)
Категорически запрещено дублировать в `internal/` то, что реализовано в общей библиотеке `avtoplaneta/pkg/`:
- **`pkg/logger`**: Структурированный `log/slog` с поддержкой JSON/текста и привязкой к OTel `trace_id`.
- **`pkg/tracing`**: Инициализация OpenTelemetry TracerProvider и экспорт спанов в Grafana Tempo.
- **`pkg/postgres`**: Пул соединений PostgreSQL (`*pgxpool.Pool`) с автоматическим трейсингом `otelpgx`, `RunInTransaction`, кастомными типами (`StringArray`).
- **`pkg/redisclient`**: Клиент Redis (`*redis.Client`) со встроенным трейсингом `otelredis`.
- **`pkg/metrics`**: Единый сбор Prometheus метрик (`metrics.GinMiddleware(service)` и метрики Outbox).
- **`pkg/outbox`**: Диспетчер Transactional Outbox (PostgreSQL LISTEN/NOTIFY, поллинг, lease/claim без удержания `pgx.Tx` поверх I/O, ретраи с backoff).
- **`pkg/grpcserver` / `pkg/grpcclient`**: Серверные и клиентские фабрики gRPC с интерцепторами трейсинга (`otelgrpc`), метрик и `protovalidate`.
- **`pkg/httpserver`**: Базовый Gin сервер с graceful shutdown через `context` и `errgroup`.
- **`pkg/health`**: Liveness (`/health/live`) и Readiness (`/health/ready`) проверки с опросом БД и Redis.
- **`pkg/ginmw`**: Middleware CORS, аутентификации Traefik ForwardAuth (`RequireAuth`), ролей (`RequireRole`).
- **`pkg/constants`**: Общесистемные константы (статусы, роли, стримы, каналы).
- **`pkg/redisstream`**: `ConsumerGroupWorker` с надежным PEL-восстановлением (`XAutoClaim`) и DLQ.
- **`pkg/authcontext`**: Извлечение данных пользователя из заголовков ForwardAuth (`X-User-ID`, `X-User-Role`).
- **`pkg/httpcache`**: Хелперы валидации ETag и ответа `304 Not Modified`.
- **`pkg/cursor`**: URL-safe Base64 курсоры keyset-пагинации (`EncodeTimeID`, `DecodeTimeID`, `EncodeJSON`, `DecodeJSON`).
- **`pkg/userdirectory`**: Кэширующий gRPC-клиент каталога пользователей.
- **`pkg/env`**: Безопасное чтение переменных окружения с типизированными fallback-значениями.
- **`pkg/timeutil`**: Форматирование человекочитаемого времени на русском языке (`FormatPlural`, `FormatTimeUntil`).

### 5.4. Стандарты наблюдаемости (Observability: slog & OpenTelemetry)
- **Логирование:** Использовать только `log/slog` через `pkg/logger`. **СТРОГИЙ ЗАПРЕТ** на `fmt.Println`, `log.Println` и сторонние логгеры (logrus, zap) в продакшене.
- **Контекст:** Обязательно передавать `ctx` в логгер: `log.InfoContext(ctx, "сообщение", slog.Int64("id", id))`. Это связывает логи с трейсами по `trace_id` в Loki. Форматирование ошибок — через `logger.Err(err)`.
- **Трейсинг:** Все вызовы HTTP (`otelgin`), gRPC (`otelgrpc`), внешние запросы к PostgreSQL и Redis трассируются спанами автоматически через интерцепторы и обертки `pkg/postgres`, `pkg/redisclient`.

### 5.5. Конкурентность, файловые операции и Zero-Trust безопасность
1. **Запрет неконтролируемых горутин и потери контекста:** Запрещено создавать `context.Background()`/`context.TODO()` внутри методов `service`, `repository`, `events`, `search`, `handler`, `grpc`. Запуск фоновых задач выполняется только через `errgroup.Group` или явно отслеживаемый `sync.WaitGroup` с корректным `Shutdown(ctx)` (проверяется `goleak`). Семафоры обязаны поддерживать отмену по `ctx.Done()`.
2. **Атомарная запись файлов:** Запрещена запись в фиксированный `targetPath + ".tmp"` под `RLock()`; использовать `os.CreateTemp(dir, ...)` + `Sync()` + `Close()` + `os.Rename()` (или эксклюзивную блокировку `Lock()`).
3. **Безопасная типобезопасность и ошибки:** Запрещены небезопасные type assertions `v.(T)` без `, ok`, проглатывание ошибок сериализации/валидации и возврат внутренних `err.Error()` клиенту в HTTP 500 ответах.
4. **Zero-Trust внутри сервисов:** Наличие Traefik ForwardAuth не отменяет защиту на уровне микросервиса — все защищённые и админские маршруты обязаны подключать `pkg/ginmw.RequireAuth()` / `RequireRole()`. WebSocket-хэндлеры обязаны проверять `Origin` и контекст аутентификации (доверие query-параметру `?user_id` запрещено); gRPC-хэндлеры не могут подменять идентификатор вызывающего пользователя на `0`.

---

## 6. Критические доменные инварианты (Inventory & Orders)

### 6.1. Семантика поля `quantity` (ЖЕЛЕЗНЫЙ ЗАКОН СКЛАДА)
1. `quantity > 0` — деталь в наличии на складе.
2. `quantity == 0` — дефектная ведомость / спецпозиция. **ОБЯЗАНЫ ОСТАВАТЬСЯ ВИДИМЫМИ** в каталоге, поиске, UI и XML-выгрузках.
3. `quantity == -1` — деталь списана/продана по заказу. Маркер сокрытия из выдачи.
> **ПРАВИЛО ЗАПРОСОВ SQL, ELASTICSEARCH И ДОМЕНА:**  
> При выборке деталей для каталога, поиска и XML-выгрузок **ВСЕГДА** использовать условие:  
> `quantity >= 0` (включает нули и отсекает проданные `-1`).  
> ❌ **ЗАПРЕЩЕНО:** `quantity > 0` или `quantity < 1` при фильтрации выдачи.

### 6.2. Идемпотентность списаний
Списание остатков (`DecreasePartQuantity`) фиксируется в таблице `part_stock_operations` с уникальным ключом `operation_id` (защита от повторных списаний при сетевых сбоях). При исчерпании остаток переходит в `-1`.

### 6.3. Клиенты и дедупликация (CRM)
Телефон покупателя нормализуется через `parseBuyerInfo(raw)` к формату `+7XXXXXXXXXX`. На уровне БД действует `UNIQUE INDEX idx_customers_unique_phone`. При дубликатах API возвращает `409 Conflict`.

---

## 7. Межсервисные контракты и маршрутизация Traefik

- **100% межсервисных вызовов — строго через gRPC (Protobuf):** Внутренний межсервисный HTTP и прямой доступ к чужим БД запрещены. Контракты в `backend/proto/`. После правок запускать `make proto`.
- **Стандарты Protobuf и парсинга ID:**
  - Buf CLI, категория `STANDARD` Google API Style Guide (парные `<Method>Request` и `<Method>Response`).
  - Валидация входных данных строго декларативная через правила `buf.validate` (CEL), без ручных проверок в хэндлерах.
  - **Bigint Standard:** Все идентификаторы сущностей (`id`, `user_id`, `part_id`, `order_id` и срезы `ids`) объявляются strictly `int64` (соответствует `BIGSERIAL` в PostgreSQL). Запрещены `int32`/`uint32` для PK/FK, а также `strconv.ParseUint(..., 32)` / `ParseInt(..., 32)` для ID в HTTP/gRPC/events парсерах.
  - Методы конвертеров: доменные модели обязаны иметь метод `(m *Model) ToProto() *protov1.Model`.
  - Безопасные геттеры: чтение полей входящих gRPC-запросов выполняется строго через `req.Get...()`.
- **Маршрутизация Traefik:**
  - `/api/v1/*` — типизированный gRPC-Gateway.
  - `/api/*` — фасадный REST Gin для multipart-загрузок фото, файлов Excel, XML-фидов и WebSocket (`/api/messaging/ws`).
  - Проверка прав: централизованно через Traefik ForwardAuth (`auth-service /auth/verify`), заголовки извлекаются через `pkg/authcontext` с обязательным дублированием проверки через `pkg/ginmw` внутри сервиса.

---

## 8. Стандарты клиентских приложений

Подробные стандарты разработки фронтенда и мобильного приложения вынесены в специализированные файлы:
- **Web SPA (React 19 / TypeScript / Vite / TanStack Query v5):** [frontend/AGENTS.md](frontend/AGENTS.md) (INP < 200ms, параллельная загрузка изображений, инвалидация кэшей, debounced поиск).
- **Mobile (Flutter / Riverpod / Dio / GoRouter):** [AvtoplanetaApp/AGENTS.md](AvtoplanetaApp/AGENTS.md) (реестр эндпоинтов `api_endpoints.dart`, оффлайн кэш Hive, отказоустойчивость Dio).

---

## 9. Пошаговый чеклист реализации фичи (Senior Engineering Playbook)

Перед сдачей задачи инженер/агент выполняет шаги:
```
[ ] 1. АРХИТЕКТУРНЫЙ АНАЛИЗ И АУДИТ АНТИПАТТЕРНОВ:
       - Сформулированы развилки (gRPC vs Streams; DDL; ES)? Задан ли вопрос пользователю?
       - Проверен ли затрагиваемый код на соответствие стандартам? Сообщено ли пользователю о найденных антипаттернах (сырой SQL, дублирование, засорение домена)?
[ ] 2. БАЗА ДАННЫХ И МИГРАЦИИ:
       - Обновлена декларативная схема db/schema/ и сгенерирована миграция make db-diff (проверен RENAME, fillfactor/autovacuum, backfill)?
       - Выравнивание полей в DDL по правилу «8 -> 4 -> 2 -> 1 -> Varlena» (Zero-Padding)?
       - Добавлен WITH (fillfactor = 85) для часто обновляемых таблиц (HOT updates)?
       - Исключены неограниченные SELECT без LIMIT; добавлена keyset-пагинация?
       - Добавлен GIN gin_trgm_ops индекс при использовании ILIKE поиска?
       - Запросы в db/queries/*.sql используют CTE, именованные sqlc.arg и индексы на все FK?
       - Исключены RETURNING * + ручной .Scan() и невалидированные map в squirrel.Update?
       - Выполнен sqlc generate?
[ ] 3. МЕЖСЕРВИСНЫЕ КОНТРАКТЫ И БЕЗОПАСНОСТЬ:
       - Обновлены proto-файлы? Выполнен make proto?
       - Соблюден ли Bigint Standard (int64 и ParseInt(..., 64)), безопасные .Get...() и CEL?
       - Подключены pkg/ginmw.RequireAuth/RequireRole на всех защищённых маршрутах сервиса?
[ ] 4. ВНУТРЕННЯЯ АРХИТЕКТУРА И РЕЗИЛЬЕНТНОСТЬ:
       - Переиспользованы пакеты из backend/pkg/* (logger, postgres, outbox, metrics, env, timeutil, cursor)?
       - Логирование через slog.*Context(ctx) с пробросом OTel trace_id?
       - Соблюден доменный инвариант quantity >= 0 (включая export-service и stats)?
       - Использован Transactional Outbox (без Dual-Write и без удержания pgx.Tx поверх I/O)?
       - Обработана отмена контекста и Graceful Shutdown (без голых go func() вне errgroup)?
[ ] 5. ФИКСАЦИЯ РЕШЕНИЙ И ДОКУМЕНТАЦИЯ:
       - Новые паттерны, пакеты pkg/*, утилиты tools/*, инварианты и маршруты отражены в docs/DECISIONS.md и профильной документации (backend/ARCHITECTURE.md, backend/pkg/README.md, ORDERS_BUSINESS_LOGIC.md, TRAEFIK-README.md, MONITORING-README.md, README.md)?
       - Выполнена синхронизация зеркала: cd frontend && npm run sync:docs?
       - При правке AGENTS.md синхронизирована копия в .agents/AGENTS.md?
[ ] 6. СБОРКА И ТЕСТИРОВАНИЕ (QUALITY GATE):
       - make vet (check-schema + check-docs + go vet + avtolint) проходит без ошибок?
       - make build-services (-tags="sonic avx") и make test (-race, включая goleak) проходят?
[ ] 7. ЛОКАЛЬНЫЙ КОММИТ:
       - git add и git commit с осмысленным Conventional Commit сообщением.
       - СТРОГИЙ ЗАПРЕТ НА git push!
```

---

## 10. Коммуникация, Git и Workflow

- **Язык общения:** **ИСКЛЮЧИТЕЛЬНО РУССКИЙ ЯЗЫК**. Все ответы, комментарии к коду и отчеты формулируются на русском языке.
- **Фиксация решений и актуальность документации:** При добавлении нового паттерна, модуля в `backend/pkg/*`, утилиты в `backend/tools/*`, миграции с новым инвариантом, маршрута Traefik или изменении бизнес-логики агент **обязан** добавить запись в [`docs/DECISIONS.md`](docs/DECISIONS.md), обновить затронутую документацию, выполнить `cd frontend && npm run sync:docs` и проверить `cd backend && make check-docs` (`scripts/check_docs.sh`).
- **Локальные коммиты:** Обязательна фиксация изменений через `git add` и `git commit` в формате Conventional Commits (`feat(...)`, `fix(...)`, `docs(...)`).
- **СТРОГИЙ ЗАПРЕТ НА `git push`:** **НИКОГДА не выполнять `git push` от имени пользователя.** Пуш веток выполняет исключительно человек.
- **Docker Compose:** Всегда использовать синтаксис `docker compose` (с пробелом). Команда `docker-compose` запрещена.
