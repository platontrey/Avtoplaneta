export PATH := $(PATH):$(HOME)/go/bin:$(shell go env GOPATH 2>/dev/null)/bin

.DEFAULT_GOAL := help
.PHONY: help proto proto-lint proto-format proto-breaking proto-clean proto-deps proto-rebuild \
        build-all build-services build-binaries deps start-dev test test-integration \
        lint vet check-schema check-domain db-diff db-schema-check check-docs check vehicle-catalog setup-hooks new-service swagger-ui godoc \
        reconcile-dry-run reconcile-apply drom-login

GO_MODULES := pkg auth-service orders-service parts-service messaging-service export-service template-service

help: ## Показать интерактивную справку по всем командам бэкенда
	@echo "Доступные команды backend/Makefile:"
	@echo ""
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-22s\033[0m %s\n", $$1, $$2}'
	@echo ""
	@echo "Примеры:"
	@echo "  make proto                  - Скомпилировать protobuf и обновить OpenAPI"
	@echo "  make swagger-ui             - Запустить локальный Swagger UI на http://localhost:8088"
	@echo "  make lint                   - Запустить go vet, avtolint (AST-инварианты) и golangci-lint"
	@echo "  make check-schema           - Проверить структуру db/schema, db/embed.go и sqlc.yaml"
	@echo "  make db-diff SVC=.. NAME=.. - Сгенерировать миграцию из изменений db/schema/"
	@echo "  make db-schema-check        - Сверить db/schema/ и db/migrations/ через pgschema (Docker)"
	@echo "  make check-docs             - Проверить актуальность документации, ADR и зеркала frontend/src/docs"
	@echo "  make check                  - Полная проверка: lint + build-services + test"
	@echo "  make test                   - Запустить юнит-тесты всех микросервисов (-race)"
	@echo "  make build-services         - Проверить компиляцию всех микросервисов"
	@echo "  make reconcile-dry-run      - Проверить расхождения заказов, остатков, выручки и outbox (без записи)"
	@echo "  make reconcile-apply        - Применить идемпотентную сверку БД (orders/parts/auth)"
	@echo "  make drom-login             - Запустить интерактивную Go-утилиту входа в Drom через видимый браузер"
	@echo "  make new-service NAME=...   - Создать новый микросервис из шаблона"

# Генерация Go-кода из proto-файлов и синхронизация OpenAPI спецификации
proto: ## Сгенерировать Go-код и OpenAPI спецификацию из proto-файлов через Buf CLI
	@echo "Generating protobuf code..."
	cd proto && buf generate
	cd proto && buf generate --template buf.gen.swagger.yaml
	@mkdir -p ../frontend/src/data
	cp gen/swagger/api.swagger.json ../frontend/src/data/swagger.json
	@echo "Protobuf and OpenAPI specification generated and synced to frontend."

# Настройка git hooks для автоматической генерации при коммитах
setup-hooks: ## Настроить git hooks для валидации и генерации перед коммитами
	git config core.hooksPath .githooks
	chmod +x ../.githooks/* 2>/dev/null || true
	@echo "Git hooks configured successfully (.githooks)."

# Обновление справочника марок и моделей с drom.ru
vehicle-catalog: ## Синхронизировать справочник марок и моделей с drom.ru
	cd tools/vehicle-catalog-sync && go mod tidy && go run . -out ../../parts-service/vehicles/vehicles.json
	cd parts-service && go test -run Vehicle ./...
	@echo "Готово. Проверьте дифф parts-service/vehicles/vehicles.json перед коммитом."

# Идемпотентная сверка БД (orders-db, parts-db, auth-db)
reconcile-dry-run: ## Проверить расхождения завершённых заказов, остатков, выручки и outbox (dry-run)
	cd tools/reconcile && go run . -dry-run=true

reconcile-apply: ## Применить идемпотентную сверку завершённых заказов, остатков и outbox
	cd tools/reconcile && go run . -dry-run=false

drom-login: ## Запустить интерактивную Go-утилиту входа в Drom через видимый браузер
	cd tools/drom-login && go run .

# Линтинг proto-файлов
proto-lint: ## Запустить строгий линтинг Protobuf (Buf CLI, категория STANDARD)
	cd proto && buf lint

# Автоформатирование proto-файлов
proto-format: ## Отформатировать proto-файлы по Google API Style Guide (buf format -w)
	cd proto && buf format -w

# Проверка обратной совместимости API относительно ветки main
proto-breaking: ## Проверить обратную совместимость proto-контрактов относительно ветки main
	cd proto && buf breaking --against '.git#branch=main'

# Очистка сгенерированного кода (сохраняя go.mod и go.sum)
proto-clean: ## Удалить весь ранее сгенерированный Protobuf/gRPC код
	rm -rf gen/auth gen/messaging gen/orders gen/parts gen/swagger gen/google

# Установка зависимостей для protobuf и Buf тулчейна
proto-deps: ## Установить генераторы Protobuf, gRPC-Gateway, OpenAPI и Buf CLI
	go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
	go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
	go install github.com/grpc-ecosystem/grpc-gateway/v2/protoc-gen-grpc-gateway@latest
	go install github.com/grpc-ecosystem/grpc-gateway/v2/protoc-gen-openapiv2@latest
	go install github.com/bufbuild/buf/cmd/buf@latest

# Полная перегенерация
proto-rebuild: proto-clean proto ## Полная перегенерация Protobuf с предварительной очисткой

# Проверка структуры db/schema, db/embed.go и sqlc.yaml (единый источник правды без дубля миграций)
check-schema: ## Проверить структуру db/schema, db/embed.go и sqlc.yaml
	@bash scripts/check-schema.sh

db-diff: ## Сгенерировать SQL-миграцию из изменений db/schema/: make db-diff SVC=parts-service NAME=add_col
	@bash scripts/db-diff.sh diff "$(SVC)" "$(NAME)"

db-schema-check: ## Проверить консистентность db/schema/ и db/migrations/ через pgschema
	@bash scripts/db-diff.sh check "$(SVC)"

# Проверка отсутствия устаревшего домена в коде, тестах и конфигах
check-domain: ## Проверить отсутствие старого домена в репозитории
	@if git -C .. grep -nI -E '[b]ackend-server\.ru' -- ':!backend/migration/' ':!*.log'; then \
		echo "❌ Найден устаревший домен! Используйте constants.DefaultPublicOrigin (https://avtoplaneta70.ru)." >&2; \
		exit 1; \
	fi
	@echo "Legacy domain check passed."

# Проверка актуальности и синхронизации документации (ADR, pkg/*, tools/*, зеркало frontend/src/docs)
check-docs: ## Проверить актуальность документации и синхронизацию с frontend/src/docs
	@bash ../scripts/check_docs.sh

# Кастомный AST-анализатор (avtolint) + стандартный go vet + структура схем + домен + документация
vet: check-schema check-domain check-docs ## Прогнать go vet, avtolint, проверку схем, домена и документации
	@echo "Building avtolint AST analyzer..."
	@mkdir -p bin
	cd tools/avtolint && go test ./... && go build -o ../../bin/avtolint .
	@set -e; \
	pids=""; \
	for mod in $(GO_MODULES); do \
		(echo ">>> go vet + avtolint: $$mod" && cd "$$mod" && go vet -tags="sonic avx" ./... && go vet -vettool=../bin/avtolint -tags="sonic avx" ./...) & \
		pids="$$pids $$!"; \
	done; \
	(echo ">>> go vet: tools/reconcile" && cd tools/reconcile && go vet ./...) & \
	pids="$$pids $$!"; \
	(echo ">>> go vet: tools/drom-login" && cd tools/drom-login && go vet ./...) & \
	pids="$$pids $$!"; \
	fail=0; \
	for p in $$pids; do \
		if ! wait "$$p"; then fail=1; fi; \
	done; \
	exit $$fail
	@echo "All modules passed go vet and avtolint!"

lint: vet ## Запустить avtolint, go vet и golangci-lint (если установлен) по всем модулям
	@if command -v golangci-lint >/dev/null 2>&1; then \
		set -e; \
		pids=""; \
		for mod in $(GO_MODULES); do \
			(echo ">>> golangci-lint: $$mod" && cd "$$mod" && golangci-lint run --config=../.golangci.yml ./...) & \
			pids="$$pids $$!"; \
		done; \
		fail=0; \
		for p in $$pids; do \
			if ! wait "$$p"; then fail=1; fi; \
		done; \
		exit $$fail; \
	else \
		echo "⚠️  golangci-lint не найден в PATH (выполнены go vet и avtolint). Установите: go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest"; \
	fi

check: lint build-services test ## Полная проверка бэкенда: lint + build-services + unit-тесты

# Сборка всех сервисов (проверка компиляции)
build-all: build-services ## Алиас для build-services

build-services: ## Проверить компиляцию всех микросервисов и общих пакетов
	@set -e; \
	pids=""; \
	for svc in auth-service parts-service orders-service messaging-service export-service template-service; do \
		(cd "$$svc" && go build -tags="sonic avx" -o /dev/null ./...) & \
		pids="$$pids $$!"; \
	done; \
	(cd tools/reconcile && go build -o /dev/null ./...) & \
	pids="$$pids $$!"; \
	(cd tools/drom-login && go build -o /dev/null ./...) & \
	pids="$$pids $$!"; \
	(cd pkg && go test -run=^$$ ./...) & \
	pids="$$pids $$!"; \
	fail=0; \
	for p in $$pids; do \
		if ! wait "$$p"; then fail=1; fi; \
	done; \
	exit $$fail
	@echo "All services build OK"

# Сборка бинарников для запуска в контейнерах (без компиляции внутри Docker)
build-binaries: ## Скомпилировать статические бинарники всех сервисов в папку bin/
	@echo "Building all service static binaries in parallel..."
	@set -e; \
	pids=""; \
	for svc in auth-service parts-service orders-service messaging-service export-service template-service; do \
		(cd "$$svc" && mkdir -p bin && CGO_ENABLED=0 GOOS=linux go build -tags="sonic avx" -ldflags="-w -s" -o "bin/$$svc" .) & \
		pids="$$pids $$!"; \
	done; \
	fail=0; \
	for p in $$pids; do \
		if ! wait "$$p"; then fail=1; fi; \
	done; \
	exit $$fail
	@echo "All static binaries built successfully."

# Установка всех Go-зависимостей
deps: ## Загрузить все Go-зависимости (go mod download во всех сервисах и pkg)
	@set -e; \
	pids=""; \
	for mod in $(GO_MODULES) tools/avtolint tools/drom-login tools/reconcile gen; do \
		(cd "$$mod" && go mod download) & \
		pids="$$pids $$!"; \
	done; \
	fail=0; \
	for p in $$pids; do \
		if ! wait "$$p"; then fail=1; fi; \
	done; \
	exit $$fail
	@echo "All dependencies downloaded"

# Запуск всех сервисов в фоне (для разработки)
start-dev: ## Запустить локально все микросервисы в фоновом режиме
	cd auth-service && go run -tags="sonic avx" . &
	cd parts-service && go run -tags="sonic avx" . &
	cd orders-service && go run -tags="sonic avx" . &
	cd messaging-service && go run -tags="sonic avx" . &
	cd export-service && go run -tags="sonic avx" . &
	@echo "All services started"

# Запуск всех юнит-тестов во всех сервисах
test: ## Запустить юнит-тесты всех микросервисов и библиотеки pkg (с -race)
	@echo "Running unit tests (-race) in parallel for all modules..."
	@set -e; \
	pids=""; \
	for mod in auth-service parts-service orders-service messaging-service export-service template-service pkg; do \
		(cd "$$mod" && go test -race -tags="sonic avx" ./...) & \
		pids="$$pids $$!"; \
	done; \
	for tool in tools/avtolint tools/drom-login tools/reconcile; do \
		(cd "$$tool" && go test -race ./...) & \
		pids="$$pids $$!"; \
	done; \
	fail=0; \
	for p in $$pids; do \
		if ! wait "$$p"; then fail=1; fi; \
	done; \
	exit $$fail
	@echo "All unit tests passed!"

# Генерация нового микросервиса из эталонного шаблона
new-service: ## Создать новый микросервис: make new-service NAME=billing PORT=8086 GRPC_PORT=9086
	@bash scripts/new-service.sh "$(NAME)" "$(PORT)" "$(GRPC_PORT)"

# Запуск интеграционных тестов (требуется запущенная БД)
test-integration: ## Запустить интеграционные тесты (-tags=integration)
	@echo "Running integration tests..."
	cd auth-service && go test -tags=integration ./...
	@echo "Integration tests passed!"

# Запуск локального интерактивного Swagger UI
swagger-ui: ## Запустить Swagger UI в Docker на http://localhost:8088 для просмотра api.swagger.json
	@echo "Starting Swagger UI on http://localhost:8088 (spec: gen/swagger/api.swagger.json)..."
	docker run --rm -it -p 8088:8080 -e SWAGGER_JSON=/spec/api.swagger.json -v $(CURDIR)/gen/swagger/api.swagger.json:/spec/api.swagger.json:ro swaggerapi/swagger-ui

# Запуск сервера документации GoDoc
godoc: ## Запустить локальный сервер документации кода Go на http://localhost:6060
	@echo "Starting GoDoc documentation server on http://localhost:6060..."
	@which pkgsite >/dev/null 2>&1 && pkgsite -http=:6060 || godoc -http=:6060
