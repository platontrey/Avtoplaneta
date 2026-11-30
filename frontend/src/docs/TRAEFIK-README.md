# Traefik Ingress, TLS и ForwardAuth (`TRAEFIK-README.md`)

Руководство по edge-маршрутизации, TLS-терминации и централизованной проверке авторизации через Traefik 3.x для проекта **Avtoplaneta**.

## Быстрый старт

1. **Подготовьте переменные окружения для Docker Compose:**
   ```bash
   cp .env.docker.example .env
   ```

2. **Основные параметры в `.env`:**
   - `PUBLIC_DOMAIN` — рабочий домен площадки (по умолчанию `avtoplaneta70.ru`).
   - `ACME_EMAIL` — email для выпуска и продления сертификатов Let's Encrypt.
   - `DASHBOARD_USER`, `DASHBOARD_PASSWORD` — логин и bcrypt-хэш для Traefik Dashboard.
   - Учётные данные PostgreSQL, Redis, Elasticsearch и секреты сессий/JWT.

3. **Генерация пароля для Traefik Dashboard:**
   ```bash
   # Linux/macOS
   htpasswd -nbB admin YOUR_PASSWORD
   ```

4. **Запуск инфраструктуры (только `docker compose` с пробелом):**
   ```bash
   # Production
   docker compose up -d

   # Development (при наличии override-конфига)
   docker compose -f docker-compose.yml -f docker-compose.override.yml up
   ```

---

## Схема маршрутизации

```
Интернет / LAN ──► Traefik 3.x (:80, :443, Let's Encrypt + dynamic/middleware.yml)
                     ├──► frontend (:80)                         — React SPA (/ и /readme)
                     ├──► auth-service (:8083)                   — /auth/* (публичный/сессии), /admin/* (auth-forward-admin), ForwardAuth (/auth/verify)
                     ├──► parts-service (:8081)
                     │      ├── parts-public (priority=500)      — строго (Method(`GET`) || Method(`HEAD`)) для витрины, /uploads/*, /api/v1/inventory, /api/v1/statistics
                     │      └── parts-secure (priority=600)      — auth-forward: CRUD (/api/v1/parts, /api/addpart...), фото, дефектовки, админ/выручка
                     ├──► orders-service (:8082)  (priority=200) — auth-forward: /orders*, /admin/orders*, /api/orders*, /api/v1/orders*, /api/v1/customers*, /api/v1/monthly-sales
                     ├──► messaging-service (:8084)              — auth-forward: /api/messaging*, /api/v1/messaging* (включая WebSocket)
                     ├──► export-service (:8085)
                     │      ├── export-pricelist-http (:80, 1000)— GET /uploads/pricelist.xml, /pricelist.xml без HTTPS-редиректа (для робота Drom)
                     │      ├── export-pricelist (:443, 1000)    — HTTPS зеркало прайс-листа
                     │      └── export (auth-forward-admin)      — /api/export/*
                     └──► swagger-ui (:8080)                     — /docs, /swagger (OpenAPI v2 из backend/gen/swagger/api.swagger.json)
```

### Ключевые правила из `docker-compose.yml` и `traefik/dynamic/middleware.yml`
- **Разделение чтения и записи в `parts-service`:** роутер `parts-public` работает строго для `(Method(`GET`) || Method(`HEAD`))` (в Traefik v3 `Method(...)` принимает только 1 аргумент) с `priority=500`, а защищённый `parts-secure` (исключая `/api/v1/parts/item`) имеет `priority=600` и обязательный middleware `auth-forward@file`.
- **Паритет внешнего домена и LAN/IP-хостов:** все сервисные роутеры продублированы для `${PUBLIC_DOMAIN:-avtoplaneta70.ru}` (`www.${PUBLIC_DOMAIN:-avtoplaneta70.ru}`) и LAN/IP-адресов (`192.168.1.108`, `83.172.6.190`) с тем же набором `auth-forward@file` / `auth-forward-admin@file` (на LAN Let's Encrypt отключается, используется TLS с локальным сертификатом).
- **HTTP прайс-лист без 301-редиректа:** роутер `export-pricelist-http` слушает entrypoint `web` (`:80`) с `priority=1000`, чтобы робот Drom не падал на редиректах HTTP→HTTPS.
- **Пробрасываемые заголовки ForwardAuth:** `auth-service /auth/verify` возвращает и инжектирует в downstream-сервисы доверенные `X-User-ID`, `X-User-Email`, `X-User-Name`, `X-User-Role`.
- **Дополнительные middleware (`traefik/dynamic/middleware.yml`):** `redirect-to-https`, `security-headers` (HSTS, `frameDeny`, `contentTypeNosniff`), `rate-limit` (`100 req/min`, burst `50`), `compress-res` (`br`, `gzip`).

---

## Сервисы и порты (внутри `avtoplaneta_network`)

| Сервис | Внешний / внутренний порт | Назначение |
| :--- | :--- | :--- |
| **traefik** | `80`, `443` | Edge-прокси, TLS termination, ForwardAuth, сжатие и security headers |
| **frontend** | `80` (внутр.) | Веб-приложение React (Nginx) |
| **auth-service** | `8083` HTTP / `9083` gRPC | Аутентификация, сессии/JWT (`token_version`), ForwardAuth |
| **parts-service** | `8081` HTTP / `9081` gRPC | Каталог, остатки, дефектовки, фото, gRPC-Gateway `/api/v1/*` |
| **orders-service** | `8082` HTTP / `9082` gRPC | Заказы (3D-статусы), клиенты CRM, списание через `parts-service` |
| **messaging-service** | `8084` HTTP / `9084` gRPC | Чаты, реакции, WebSocket, интеграция с Drom |
| **export-service** | `8085` HTTP | XML-фид `pricelist.xml` (`bbolt` + `StartXMLFlusher`) |
| **swagger-ui** | `8080` (внутр.) | Интерактивная спецификация `/docs`, `/swagger` |
| **Инфраструктура** | `5432`, `6379`, `9200` | PostgreSQL, Redis, Elasticsearch |
| **Наблюдаемость** | `9090`, `9093`, `3000`, `3100`, `3200`/`4317` | Prometheus, Alertmanager, Grafana, Loki, Tempo |

---

## Полезные команды

```bash
# Просмотр логов Traefik и микросервисов
docker compose logs -f traefik auth-service parts-service orders-service export-service messaging-service

# Перезапуск и пересборка конкретного сервиса
docker compose restart parts-service
docker compose up -d --build parts-service

# Проверка конфигурации и активных роутеров
docker compose ps
curl -I https://${PUBLIC_DOMAIN:-avtoplaneta70.ru}/health/ready
curl -I http://${PUBLIC_DOMAIN:-avtoplaneta70.ru}/uploads/pricelist.xml
```

## Firewall (UFW) на сервере

```bash
# Открыть наружу только HTTP/HTTPS
sudo ufw allow 80/tcp
sudo ufw allow 443/tcp

# Закрыть внутренние порты от внешнего доступа (только 127.0.0.1 / Docker)
sudo ufw status
```

## Диагностика типовых проблем

- **401/403 на LAN-адресах или POST-запросах:** проверьте, что запрос попадает в ожидаемый `*-secure` / `*-lan` роутер с правильным `priority` (`500` для `GET/HEAD` public vs `600` для secure) и активную сессию / `token_version` в `auth-service`.
- **SSL не выпускается:** проверьте права на `traefik/acme.json` (`chmod 600 traefik/acme.json`), DNS-записи `PUBLIC_DOMAIN` и логи `docker compose logs traefik`.
- **Frontend Nginx вернул `503 JSON` на `/api/*` или `/auth/*`:** в [`frontend/nginx.conf`](frontend/nginx.conf) настроен явный запрет SPA-fallback (`index.html`) для префиксов `/api`, `/auth`, `/uploads` — проверьте, что целевой контейнер запущен и правило роутера в [`docker-compose.yml`](docker-compose.yml) соответствует синтаксису Traefik v3.
- **Drom.ru не может скачать прайс:** проверьте `curl -v http://${PUBLIC_DOMAIN:-avtoplaneta70.ru}/uploads/pricelist.xml` — ответ должен быть `200 OK` без 301/302 редиректа.
