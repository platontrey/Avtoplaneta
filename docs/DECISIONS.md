# Журнал архитектурных решений и паттернов Avtoplaneta (`docs/DECISIONS.md`)

Единый реестр реализованных архитектурных решений, надёжностных паттернов и инфраструктурных изменений проекта **Avtoplaneta**.

> **Правило ведения журнала:**  
> При добавлении нового переиспользуемого паттерна, модуля в `backend/pkg/*`, CLI-утилиты в `backend/tools/*`, критичного инварианта БД/склада, маршрута Traefik или изменения межсервисного контракта разработчик / ИИ-агент **обязан** добавить запись `ADR-NNN` в этот файл, обновить профильный документ (`backend/ARCHITECTURE.md`, `backend/pkg/README.md`, `ORDERS_BUSINESS_LOGIC.md`, `TRAEFIK-README.md`, `MONITORING-README.md`, `README.md`) и выполнить синхронизацию `cd frontend && npm run sync:docs`. Проверка актуальности выполняется через `make check-docs` (`scripts/check_docs.sh`).

---

## Формат записи
- **ID / Статус:** `ADR-NNN` · Принят (`Accepted`) / Заменён (`Superseded`)
- **Контекст:** какая проблема или узкое место решались
- **Решение:** что именно реализовано в коде и какие модули/таблицы задействованы
- **Последствия / Контракты:** какие инварианты обязаны соблюдать сервисы и последующие доработки

---

## ADR-001 — Keyset-пагинация (`pkg/cursor`), выравнивание DDL и HOT updates
- **Статус:** Принят (`6d0b22e`)
- **Контекст:** Постраничная выборка через `OFFSET` деградирует на больших таблицах, а произвольный порядок колонок и дефолтный `fillfactor = 100` вызывают padding и Index Bloat при частых обновлениях.
- **Решение:**
  - Добавлен общий пакет [`backend/pkg/cursor`](file:///run/media/platontrey/01D740DD76155AA0/Projects/Avtoplaneta/backend/pkg/cursor/cursor.go) (`EncodeTimeID`, `DecodeTimeID`, `EncodeJSON`, `DecodeJSON`) с сохранением `int64` через `UseNumber`.
  - В таблицах с частыми обновлениями применяется `WITH (fillfactor = 85)` и порядок колонок `8 -> 4 -> 2 -> 1 -> Varlena`.
- **Контракты:** Все новые списочные выборки проектируются на курсорной пагинации `(created_at, id) < ($cursor_time, $cursor_id)` вместо `OFFSET`.

## ADR-002 — Lease-диспетчер Transactional Outbox и PEL-восстановление Redis Streams
- **Статус:** Принят (`6d0b22e`)
- **Контекст:** Удержание длинной БД-транзакции (`FOR UPDATE SKIP LOCKED`) поверх сетевых вызовов (Elasticsearch / gRPC / Redis) блокирует пул соединений и создаёт риск дедлоков; потерянные консьюмерами сообщения зависают в Redis Pending Entries List (PEL).
- **Решение:**
  - [`backend/pkg/outbox`](file:///run/media/platontrey/01D740DD76155AA0/Projects/Avtoplaneta/backend/pkg/outbox) переведён на короткую транзакцию захвата (`claim/lease` через `locked_until` и `status = 'processing'`) с `LISTEN/NOTIFY` и фоновым поллингом.
  - [`backend/pkg/redisstream`](file:///run/media/platontrey/01D740DD76155AA0/Projects/Avtoplaneta/backend/pkg/redisstream) выполняет `ConsumerGroupWorker` с `XAUTOCLAIM` для восстановления зависших сообщений из PEL и отправкой неисправимых событий в DLQ строго до `XACK`.
- **Контракты:** Внешний сетевой I/O внутри диспетчера Outbox выполняется строго вне `pgx.Tx`.

## ADR-003 — Кастомный AST-анализатор `avtolint` и единый Git pre-commit Quality Gate
- **Статус:** Принят (`6d0b22e`, `92e5ee8`)
- **Контекст:** Обычный `go vet` не ловит нарушения архитектурных правил проекта (протечка импортов в `domain`, `quantity > 0` вместо `quantity >= 0`, `context.Background()` внутри слоёв, голые `go func()`, 32-битный парсинг ID, сырые `map` в `squirrel.Update`).
- **Решение:**
  - В [`backend/tools/avtolint`](file:///run/media/platontrey/01D740DD76155AA0/Projects/Avtoplaneta/backend/tools/avtolint/analyzers.go) реализованы 7 AST-анализаторов: `contextloss`, `layerboundary`, `partsinvariant`, `noplainprint`, `untrackedgo`, `bigintparse`, `rawmapupdate`.
  - Проверка встроена в `make vet` / `make check`, [`.githooks/pre-commit`](file:///run/media/platontrey/01D740DD76155AA0/Projects/Avtoplaneta/.githooks/pre-commit) (`make setup-hooks`) и CI ([`.github/workflows/ci.yml`](file:///run/media/platontrey/01D740DD76155AA0/Projects/Avtoplaneta/.github/workflows/ci.yml)).

## ADR-004 — Гарантированная доставка списания остатков при `CreateOrder` / `CompleteOrder`
- **Статус:** Принят (`4546c06`)
- **Контекст:** При временном сбое gRPC, перезапуске контейнера или гонке между созданием и завершением заказа запчасть могла остаться несписанной (`quantity != -1`), либо критичное событие Outbox прекращало ретраи после исчерпания лимита попыток.
- **Решение:**
  - В [`CompleteOrder`](file:///run/media/platontrey/01D740DD76155AA0/Projects/Avtoplaneta/backend/orders-service/internal/service/lifecycle.go#L700-L773) выполняется идемпотентный синхронный контрольный вызов `DecreaseQuantity` (`operation_id = create-order-<orderID>-part-<partID>`) до фиксации завершения в БД.
  - В той же ACID-транзакции `orders-db` пишутся завершение заказа, `sales_history` и событие `order_completed` со списком позиций в `outbox_events`.
  - Диспетчер Outbox ([`handleOrderCompleted`](file:///run/media/platontrey/01D740DD76155AA0/Projects/Avtoplaneta/backend/orders-service/internal/outbox/dispatcher.go#L421-L492)) повторно доводит списание всех позиций в `parts-service` до публикации события в Redis Stream, а критичные складские события (`order_created`, `order_completed`, `order_deleted`, `order_cancelled`, `order_item_*`) имеют бесконечный экспоненциальный backoff с потолком `600s`.
- **Контракты:** Все складские операции по заказу обязаны использовать детерминированные `operation_id` через `part_stock_operations`; прямое неидемпотентное списание запрещено.

## ADR-005 — Идемпотентный учёт выручки (`processed_order_earnings`)
- **Статус:** Принят (`4546c06`)
- **Контекст:** При ретраях доставки события `order_completed` или повторном откате заказа итоговая выручка `earnings(id=1).total_amount` могла учитываться дважды.
- **Решение:**
  - Добавлена миграция `parts-service` [`000016_add_earnings_idempotency`](file:///run/media/platontrey/01D740DD76155AA0/Projects/Avtoplaneta/backend/parts-service/db/migrations/000016_add_earnings_idempotency.up.sql) с таблицей `processed_order_earnings (order_id PK, amount, created_at)` (`WITH (fillfactor = 85)`).
  - [`UpdateTotalEarningsForOrder`](file:///run/media/platontrey/01D740DD76155AA0/Projects/Avtoplaneta/backend/parts-service/internal/repository/statistics.go) и `ReverseOrderEarnings` атомарно в транзакции проверяют/фиксируют `order_id` перед изменением `earnings.total_amount`.

## ADR-006 — Ролевое разделение заказов, 3-мерная статусная модель и защита коммерческих полей
- **Статус:** Принят (`098b52c`, `bbc8b0b`, `619372f`, `3d99024`, `4546c06`)
- **Контекст:** Общая таблица заказов открывала складскому персоналу цены/скидки/CRM-контакты, а единый цветовой статус смешивал сборку на складе, оплату и стадию сделки.
- **Решение:**
  - Внедрена трёхмерная модель статусов: общий (`new`, `processing`, `ready`, `completed`, `cancelled` с обратной совместимостью legacy-цветов), складской WMS (`warehouse_status`) и финансовый (`payment_status`).
  - В [`order_handlers.go`](file:///run/media/platontrey/01D740DD76155AA0/Projects/Avtoplaneta/backend/orders-service/internal/handler/order_handlers.go) для роли `operator` принудительно обнуляются/маскируются цены, скидки и итоговая сумма заказа, а также ограничиваются запрещённые складские переходы (завершение, отмена, удаление).

## ADR-007 — Отзыв токенов (`token_version`), проверка доступа в чатах и буферизованный flush XML-прайса
- **Статус:** Принят (`4f3220b`)
- **Контекст:** При смене роли или блокировке пользователя старые JWT/сессии могли оставаться валидными до истечения TTL; в `messaging-service` не все операции проверяли членство в чате; частые события в `export-service` создавали избыточные перезаписи `pricelist.xml`.
- **Решение:**
  - В `auth-service` добавлена миграция [`000007_add_user_token_version`](file:///run/media/platontrey/01D740DD76155AA0/Projects/Avtoplaneta/backend/auth-service/db/migrations/000007_add_user_token_version.up.sql): при блокировке/смене роли/пароля инкрементируется `token_version`, инвалидируя выданные токены и кэш сессий.
  - В `messaging-service` усилена проверка участия пользователя в диалоге и прав администратора на уровне сервиса и роутинга.
  - В `export-service` добавлен фоновый `StartXMLFlusher` (debounced flush поверх инкрементального слепка `bbolt`) под управлением `errgroup` и graceful shutdown.

## ADR-008 — Метод-зависимая маршрутизация Traefik с приоритетами и LAN ForwardAuth
- **Статус:** Принят (`2ff6aeb`, `4f3220b`, исправлено в `6419f47`)
- **Контекст:** Роутеры без фильтра метода и явных приоритетов перехватывали мутирующие запросы либо обходили `auth-forward` на LAN/IP-хостах (`192.168.1.108`, `83.172.6.190`).
- **Решение:**
  - В [`docker-compose.yml`](file:///run/media/platontrey/01D740DD76155AA0/Projects/Avtoplaneta/docker-compose.yml) публ. витрина `parts-public` ограничена `(Method(`GET`) || Method(`HEAD`))` (синтаксис Traefik v3) с `priority=500`, а в `orders` добавлен `/api/v1/monthly-sales`, а все мутации, админ-эндпоинты и выручка вынесены в `parts-secure` (`priority=600`) с middleware `auth-forward@file`.
  - Аналогичные правила `*-lan` приведены к единому контракту ForwardAuth, а домен переведён на `${PUBLIC_DOMAIN:-avtoplaneta70.ru}` (`d77492d`).

## ADR-009 — Полный стек наблюдаемости (Tempo 3.0 OTLP, Loki, Promtail, Alertmanager, cAdvisor)
- **Статус:** Принят (`2ff6aeb`)
- **Контекст:** Локальных метрик Prometheus без централизованных логов, распределённых трейсов и алертинга недостаточно для диагностики межсервисных цепочек gRPC/Outbox.
- **Решение:**
  - В [`docker-compose.yml`](file:///run/media/platontrey/01D740DD76155AA0/Projects/Avtoplaneta/docker-compose.yml) развёрнут единый контур: `Prometheus` (`:9090`), `Alertmanager` (`:9093`, Telegram/Email), `Node Exporter`, `cAdvisor`, `Grafana` (`:3000`, `ru-RU` provisioning), `Tempo 3.0` (OTLP gRPC `:4317`, HTTP `:4318`) и `Loki` (`:3100`) + `Promtail`.

## ADR-010 — CLI-утилита идемпотентной сверки БД (`backend/tools/reconcile`)
- **Статус:** Принят (`a61e713`)
- **Контекст:** После прошлых сбоев и до внедрения ADR-004/ADR-005 в продакшн-БД могут оставаться завершённые заказы с несписанными деталями, отсутствующие записи `processed_order_earnings` или зависшие события `outbox_events`.
- **Решение:**
  - Реализована утилита [`backend/tools/reconcile`](file:///run/media/platontrey/01D740DD76155AA0/Projects/Avtoplaneta/backend/tools/reconcile/main.go) с целями `make reconcile-dry-run` (по умолчанию безопасный режим без записи) и `make reconcile-apply`.
  - Поддерживает детерминированную дедупликацию по `part_stock_operations` (`reconcile-order-<orderID>-part-<partID>`), эмиссию `part_updated` в `outbox_events`, заполнение `processed_order_earnings` и сброс зависших/failed событий Outbox в `pending`.

## ADR-011 — Защита от SPA-fallback в Nginx (`503 JSON`) и синхронная остановка при деплое
- **Статус:** Принят (`6419f47`)
- **Контекст:** При несовпадении роутера Traefik или во время поочерёдного рестарта бэкенд-контейнеров запросы `/api/*` попадали во `frontend` Nginx, который отдавал `index.html` со статусом `200 OK` вместо ошибки API (`Ошибка маршрутизации API (200)`), а горячий рестарт вызывал рассинхрон версий фронта и бэкенда.
- **Решение:**
  - В [`frontend/nginx.conf`](file:///run/media/platontrey/01D740DD76155AA0/Projects/Avtoplaneta/frontend/nginx.conf) для `^/(api|auth|uploads)(/|$)` настроен принудительный ответ `503` с `application/json` и `Cache-Control: no-store`.
  - В [`.github/workflows/deploy.yml`](file:///run/media/platontrey/01D740DD76155AA0/Projects/Avtoplaneta/.github/workflows/deploy.yml) после сборки всех образов прикладные сервисы (`frontend`, `auth-service`, `parts-service`, `orders-service`, `messaging-service`, `export-service`) останавливаются единым `docker compose stop` и поднимаются заново через `docker compose up -d --remove-orphans` (не затрагивая БД и Traefik).
- **Контракты:** Nginx фронтенда никогда не должен возвращать `index.html` на путях `/api/*`, `/auth/*`, `/uploads/*`.

## ADR-012 — Верификация авторизации Drom, 2FA-состояние и изоляция `drom_session.json`
- **Статус:** Принят (`10efa46`, дополнено)
- **Контекст:** Анонимная cookie `ring` выдаётся Drom уже при первом `GET /sign`, из-за чего проверка `hasAuthCookie || hasRing` ложно считала редирект на капчу/подтверждение успешным входом и перезаписывала живую сессию. Кроме того, 2FA-шаг терял промежуточные cookie и форму подтверждения, а файл `drom_session.json` хранился в эфемерном слое контейнера. Также небраузерный HTTP-логин с сервера может блокироваться антиботом Drom (Bottopotamus/reCAPTCHA), поэтому необходимы надёжные способы получения сессии из настоящего окна браузера.
- **Решение:**
  - Интеграция с Drom вынесена в выделенный инфраструктурный пакет [`backend/messaging-service/internal/drom/`](file:///run/media/platontrey/01D740DD76155AA0/Projects/Avtoplaneta/backend/messaging-service/internal/drom/client.go) (`client.go`, `auth.go`, `session_store.go`, `html_parser.go`, `cookies.go`), а `internal/service` делегирует через интерфейс `drom.Client`.
  - Успех входа определяется только по реальным авторизационным cookie (`uid`, `login`, `boobs`) с обязательной предварительной проверкой `inbox-list` (`verifyCookies`) до записи `drom_session.json`; тело POST-формы кодируется в `windows-1251` (`encodeFormValuesCP1251`) без искажения пробелов пароля.
  - Промежуточная 2FA-сессия (cookie, `action`, скрытые поля и имя поля кода) сохраняется в Redis по ключу `drom:login:pending:<sha256(login)>` с TTL `5m` (с in-memory fallback).
  - В [`cookies.go`](file:///run/media/platontrey/01D740DD76155AA0/Projects/Avtoplaneta/backend/messaging-service/internal/drom/cookies.go) (`parseCookies`) и [`DromAuthDialog.tsx`](file:///run/media/platontrey/01D740DD76155AA0/Projects/Avtoplaneta/frontend/src/components/DromAuthDialog.tsx) добавлена универсальная поддержка вставки **`Copy as cURL`** (bash и Windows cmd), массивов Cookie-Editor JSON, Netscape `cookies.txt` и заголовка `Cookie:` с дедупликацией и отсевом служебных атрибутов.
  - В [`AvtoplanetaApp`](file:///run/media/platontrey/01D740DD76155AA0/Projects/Avtoplaneta/AvtoplanetaApp/lib/features/messaging/widgets/drom_webview_login_page.dart) добавлен интерактивный вход через встроенный `WebView` с извлечением `HttpOnly`-кук через нативный `CookieManager` (`MethodChannel`), а для ПК добавлена Go CLI-утилита [`backend/tools/drom-login`](file:///run/media/platontrey/01D740DD76155AA0/Projects/Avtoplaneta/backend/tools/drom-login/main.go) (`make drom-login`) с видимым окном браузера через CDP.
  - В [`docker-compose.yml`](file:///run/media/platontrey/01D740DD76155AA0/Projects/Avtoplaneta/docker-compose.yml) для `messaging-service` выделен постоянный volume `messaging-data:/app/data` (`chmod 700`) и задан `DROM_SESSION_FILE=/app/data/drom_session.json`.
- **Контракты:** Сессионные cookie Drom никогда не размещаются в `/app/uploads` (статическая раздача); невалидные или непроверенные cookie не перезаписывают существующий `drom_session.json`.

## ADR-013 — Декларативная схема БД (`db/schema/`) как Source of Truth и единый `db/embed.go`
- **Статус:** Принят
- **Контекст:** Инкрементальные миграции `000001..0000XX` превратились в хронологический лог без единого представления актуальной структуры таблиц, требовали двойного копирования в `db/migrations/` и `internal/repository/migrations/` (`check-migrations`), а правки старых файлов задним числом привели к дрифту индексов на продакшн-БД (`avtoplaneta_auth`, `avtoplaneta_messaging`, `avtoplaneta_orders`, `avtoplaneta_parts`). При этом чистый отказ от версионированных миграций в пользу `schema apply` не подходит, так как `pgschema` не отслеживает параметры хранения `WITH (fillfactor / autovacuum_*)`, не управляет `CREATE EXTENSION pg_trgm` и не решает data-backfill'ы.
- **Решение:**
  - Для каждого сервиса с БД (включая [`backend/template-service`](file:///run/media/platontrey/01D740DD76155AA0/Projects/Avtoplaneta/backend/template-service/README.md)) введена структурированная декларативная схема `db/schema/` (`main.sql`, `tables/*.sql`, `functions/*.sql`, `sequences/*.sql`) как единственный Source of Truth; `sqlc.yaml` настроен на `schema: "db/schema/tables/"`.
  - Встраивание миграций перенесено в единый пакет `db/embed.go` (`db.MigrationsFS`), дублирующая папка `internal/repository/migrations/` и правило `check-migrations` удалены; взамен добавлена проверка [`backend/scripts/check-schema.sh`](file:///run/media/platontrey/01D740DD76155AA0/Projects/Avtoplaneta/backend/scripts/check-schema.sh) (`make check-schema`).
  - Генерация деплой-миграций из diff'а `db/schema/` и проверка консистентности автоматизированы в [`backend/scripts/db-diff.sh`](file:///run/media/platontrey/01D740DD76155AA0/Projects/Avtoplaneta/backend/scripts/db-diff.sh) (`make db-diff`, `make db-schema-check`), а раннер [`postgres.RunMigrations`](file:///run/media/platontrey/01D740DD76155AA0/Projects/Avtoplaneta/backend/pkg/postgres/postgres.go) в `backend/pkg/postgres` остаётся без изменений и продолжает безопасно накатывать миграции при старте контейнеров.
- **Контракты:** Ручная правка `db/schema/` без генерации соответствующей миграции через `make db-diff` запрещена (проверяется `make db-schema-check`); в сгенерированных `.up.sql` запрещён `CONCURRENTLY` (т.к. `RunMigrations` исполняет файлы внутри `pgx.Tx`), а `WITH (fillfactor / autovacuum_*)` и `RENAME` проверяются на ревью.
