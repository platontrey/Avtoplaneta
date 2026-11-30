# Avtoplaneta Frontend - Веб-приложение для управления автозапчастями

## Описание проекта

Веб-приложение на **React 19 + TypeScript + Vite 7** для управления инвентарём автозапчастей, заказами, клиентами и сообщениями с клиентами. Интерфейс адаптирован под роли **Admin**, **Manager** и **Operator**.

## Основные возможности

- **Управление инвентарём**: просмотр, добавление, массовое редактирование и списание запчастей, загрузка и кроп фотографий.
- **Управление заказами**: 3D-матрица статусов (`order_status`, `payment_status`, `delivery_status`), контроль прав оператора (маскирование закупочных цен и финансовых показателей).
- **Аутентификация пользователей**: локальный вход, Google OAuth, принудительная инвалидация сессий (`token_version`).
- **Сообщения и интеграция с Drom**: встроенные диалоги с клиентами (`messaging-service`) и привязка заказов.
- **Поиск и фильтрация**: полнотекстовый поиск на базе Elasticsearch (с fallback на PostgreSQL `ILIKE`).
- **Центр документации и API (`/readme`)**: встроенный OpenAPI/Swagger проводник, ADR (`docs/DECISIONS.md`), архитектурные схемы и инструкции из репозитория (`src/docs/`).
- **Админ-панель и экспорт**: управление пользователями, просмотр статистики и управление прайс-листом XML.

## Технологии

- **React 19** с **TypeScript ~5.9**
- **Vite 7** (`vite-plugin-pwa`, `vite-plugin-compression2` с Brotli)
- **TanStack React Query v5** + **React Virtual** для серверного состояния и виртуализации списков
- **React Router v7** для маршрутизации
- **Tailwind CSS v4** + **Radix UI** (`shadcn/ui`)
- **React Hook Form** + **Zod** для форм и валидации
- **Vitest** для модульного тестирования

## Структура проекта

```text
frontend/
├── scripts/
│   └── sync-docs.js         # Синхронизация Markdown-документации и swagger.json в src/docs/ и src/data/
├── src/
│   ├── components/          # Переиспользуемые UI-компоненты и страницы (Readme, MessagesPage, PartBlock...)
│   │   └── ui/              # Базовые компоненты (shadcn/ui)
│   ├── docs/                # Зеркало документации репозитория для страницы /readme (не править вручную!)
│   ├── features/            # Функциональные модули (auth, parts, orders, customers, messaging, admin, docs)
│   ├── hooks/               # Пользовательские хуки
│   ├── lib/                 # Утилиты, API-клиенты, CSRF и форматирование
│   └── data/                # swagger.json для встроенного API Explorer
└── vite.config.ts
```

## Запуск проекта

### Требования
- **Node.js 20+** (в `Dockerfile` используется `node:20-alpine`; при использовании `npm` v12 рекомендуется `Node.js 22+`)
- `npm`

### Установка зависимостей
```bash
npm install
```

### Запуск в режиме разработки
```bash
npm run dev
```
> Скрипт `predev` автоматически запускает `npm run sync:docs` перед стартом Vite.
Приложение будет доступно на `http://localhost:5173`.

### Сборка для продакшена
```bash
npm run build
```
> Скрипт `prebuild` автоматически синхронизирует документацию (`sync-docs.js`), затем запускает `tsc -b && vite build`.

### Предпросмотр сборки
```bash
npm run preview
```

## Конфигурация

### Переменные окружения
Для локальной разработки без Traefik можно создать `.env` в корне `frontend/`:

```env
# В продакшене оставляется пустым — запросы идут через относительные пути Traefik Ingress
VITE_API_BASE_URL=
VITE_GOOGLE_CLIENT_ID=your_google_client_id
```

### ESLint и TypeScript
Проверка типов и линтера:
```bash
npx tsc --noEmit
npm run lint
npm run test
```

## API интеграция

В продакшене запросы идут по относительным путям через **Traefik Ingress** (в режиме разработки проксируются из `vite.config.ts`):
- **Auth Service**: `/auth/*` — аутентификация, пользователи и ForwardAuth
- **Parts Service**: `/api/inventory/*`, `/api/parts/*`, `/api/statistics`, `/uploads/*` — каталог, остатки и фото
- **Orders Service**: `/orders/*`, `/customers/*` — заказы, клиенты и роли
- **Messaging Service**: `/api/messages/*` — чаты и сообщения Drom
- **Export Service**: `/api/export/*` — генерация и раздача XML-прайс-листа

## Безопасность

- **HttpOnly Cookies + Traefik ForwardAuth**: токены и проверка ролей выполняются на уровне шлюза и `auth-service` (`token_version`).
- **CSRF защита**: мутирующие запросы передают CSRF-токен (`src/lib/csrf.ts`).
- **Security Headers**: настроены на уровне `nginx.conf` / Traefik middleware.

## Разработка

### Доступные скрипты
- `npm run sync:docs` — синхронизировать документацию репозитория (`docs/DECISIONS.md`, `ARCHITECTURE.md`, `ORDERS_BUSINESS_LOGIC.md`, и др.) и `swagger.json` в `src/docs/` и `src/data/`
- `npm run dev` — синхронизация доков + запуск dev-сервера Vite
- `npm run build` — синхронизация доков + `tsc -b` + production-сборка Vite
- `npm run lint` — проверка ESLint
- `npm run test` — запуск unit-тестов Vitest
- `npm run preview` — предпросмотр собранного бандла
