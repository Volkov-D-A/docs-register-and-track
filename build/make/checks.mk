# Точечные проверки и диагностика. Основной запуск — make release-gate.
.PHONY: release-assets-check docs-links-check go-test go-vet govulncheck frontend-ci frontend-build frontend-lint frontend-test npm-audit integration-test integration-db-up integration-db-down db-performance-check storage-smoke-test clean _check-integration-env

GO_PACKAGES = . ./cmd/... ./internal/... ./tools/...
INTEGRATION_COMPOSE = docker compose --env-file $(if $(wildcard .env),.env,/dev/null) -p docflow-integration -f testing/compose/integration.yaml
export DOCFLOW_TEST_POSTGRES_PORT ?= 55432
DOCFLOW_TEST_BACKUP_POSTGRES_PORT ?= 55433
INTEGRATION_COVER_PACKAGES = ./internal/...
INTEGRATION_DSN = postgres://docflow_integration:docflow_integration@127.0.0.1:$(or $(strip $(DOCFLOW_TEST_POSTGRES_PORT)),55432)/docflow_test_outbox?sslmode=disable
PERFORMANCE_DIR = build/performance
PERFORMANCE_DOCUMENTS ?= 10000
PERFORMANCE_PAGE_SIZE ?= 50
PERFORMANCE_CURSOR_DEPTH ?= 0
GOVULNCHECK ?= $(shell command -v govulncheck 2>/dev/null || echo "go run golang.org/x/vuln/cmd/govulncheck@latest")

release-assets-check:
	GOCACHE=$(GOCACHE) go run ./tools/releasegen -source docs/releases.yaml -out internal/shared/releaseassets/current_release.yaml -wails-config wails.json -check

docs-links-check:
	node tools/check-markdown-links.mjs

# Удаление локальных бинарников (Go cache и данные Compose сохраняются).
clean:
	rm -rf build/bin/*

# Запуск тестов
go-test:
	$(MAKE) release-assets
	GOCACHE=$(GOCACHE) go test $(GO_PACKAGES)

# Запускает изолированные PostgreSQL, затем отдельный стек
# PostgreSQL/Samba для резервирования. Оба стека удаляются после проверки.
_check-integration-env:
	@command -v docker >/dev/null 2>&1 || (echo "docker is required for PostgreSQL integration tests" >&2; exit 1)
	@docker compose version >/dev/null 2>&1 || (echo "docker compose is required for PostgreSQL integration tests" >&2; exit 1)
	@docker info >/dev/null 2>&1 || (echo "docker daemon is not available for PostgreSQL integration tests" >&2; exit 1)
	@test -n "$(POSTGRES_VERSION)" || (echo "POSTGRES_VERSION is required for PostgreSQL integration tests" >&2; exit 1)

integration-test: _check-integration-env
	@set -eu; \
		pg_tools=$$(mktemp -d); \
		stack_started=0; \
		cleanup() { rm -f "$$pg_tools/integration-go-coverage.out" "$$pg_tools/integration-go-coverage.out.provenance" "$$pg_tools/pg_dump" "$$pg_tools/pg_restore"; rmdir "$$pg_tools"; if [ "$$stack_started" = 1 ]; then $(INTEGRATION_COMPOSE) down -v --remove-orphans; fi; }; \
		trap cleanup EXIT INT TERM; \
		evidence=build/release-evidence; \
		mkdir -p "$$evidence"; \
		rm -f "$$evidence/integration-go-coverage.out" "$$evidence/integration-go-coverage.out.provenance" "$$evidence/integration-combined-coverage.out" "$$evidence/integration-combined-coverage.out.provenance"; \
		run_id=$$(basename "$$pg_tools"); \
		source=$$(DOCFLOW_LOCAL_BUILD=1 GOCACHE=$(GOCACHE) go run ./tools/buildmeta identity); \
		stack_started=1; \
		$(INTEGRATION_COMPOSE) up -d --build --wait; \
		pg_container=$$($(INTEGRATION_COMPOSE) ps -q postgres); \
		test -n "$$pg_container"; \
		ln -s "$(CURDIR)/testing/scripts/integration-pg-tool.sh" "$$pg_tools/pg_dump"; \
		ln -s "$(CURDIR)/testing/scripts/integration-pg-tool.sh" "$$pg_tools/pg_restore"; \
		PATH="$$pg_tools:$$PATH" DOCFLOW_INTEGRATION_PG_CONTAINER="$$pg_container" DOCFLOW_INTEGRATION_DSN='$(INTEGRATION_DSN)' GOCACHE=$(GOCACHE) go test ./internal/... -run Integration -count=1 -p=1 -covermode=set -coverpkg=$(INTEGRATION_COVER_PACKAGES) -coverprofile="$$pg_tools/integration-go-coverage.out"; \
		test "$$source" = "$$(DOCFLOW_LOCAL_BUILD=1 GOCACHE=$(GOCACHE) go run ./tools/buildmeta identity)"; \
		python3 tools/merge-go-coverage.py stamp "$$run_id" "$$source" "$$pg_tools/integration-go-coverage.out"; \
		mv "$$pg_tools/integration-go-coverage.out" "$$pg_tools/integration-go-coverage.out.provenance" "$$evidence/"; \
		DOCFLOW_INTEGRATION_RUN_ID="$$run_id" DOCFLOW_TEST_POSTGRES_PORT='$(DOCFLOW_TEST_BACKUP_POSTGRES_PORT)' GOCACHE=$(GOCACHE) bash testing/scripts/backup-integration.sh; \
		python3 tools/merge-go-coverage.py merge "$$run_id" "$$source" build/release-evidence/integration-combined-coverage.out build/release-evidence/integration-go-coverage.out build/release-evidence/backup-integration/server-coverage.out

# Generates a local baseline only. It intentionally has no pass/fail latency
# threshold because Docker and developer hardware are not stable benchmark hosts.
db-performance-check: _check-integration-env
	@set -eu; \
		cleanup() { $(INTEGRATION_COMPOSE) down -v --remove-orphans; }; \
		trap cleanup EXIT INT TERM; \
		mkdir -p $(PERFORMANCE_DIR); \
		$(INTEGRATION_COMPOSE) up -d --build --wait; \
		if ! DOCFLOW_INTEGRATION_DSN='$(INTEGRATION_DSN)' GOCACHE=$(GOCACHE) go test ./internal/server/repository -run '^$$' -bench Integration -benchmem -count=1 -v > $(PERFORMANCE_DIR)/db-performance.txt 2>&1; then cat $(PERFORMANCE_DIR)/db-performance.txt; exit 1; fi; \
		if ! GOCACHE=$(GOCACHE) go run ./tools/dbperf -dsn '$(INTEGRATION_DSN)' -out $(PERFORMANCE_DIR) -documents $(PERFORMANCE_DOCUMENTS) -page-size $(PERFORMANCE_PAGE_SIZE) -cursor-depth $(PERFORMANCE_CURSOR_DEPTH) > $(PERFORMANCE_DIR)/summary.txt 2>&1; then cat $(PERFORMANCE_DIR)/summary.txt; exit 1; fi; \
		cat $(PERFORMANCE_DIR)/summary.txt

# Эти цели полезны при ручной отладке интеграционных тестов. Данные не
# предназначены для сохранения: integration-db-down удаляет volume.
integration-db-up: _check-integration-env
	$(INTEGRATION_COMPOSE) up -d --build --wait

integration-db-down: _check-integration-env
	$(INTEGRATION_COMPOSE) down -v --remove-orphans

go-vet:
	GOCACHE=$(GOCACHE) go vet $(GO_PACKAGES)

govulncheck:
	GOCACHE=$(GOCACHE) $(GOVULNCHECK) $(GO_PACKAGES)

frontend-ci:
	cd $(FRONTEND_DIR) && npm ci

frontend-build:
	cd $(FRONTEND_DIR) && npm run build

frontend-lint:
	cd $(FRONTEND_DIR) && npm run lint

frontend-test:
	cd $(FRONTEND_DIR) && npm test

npm-audit:
	cd $(FRONTEND_DIR) && npm audit --audit-level=critical

storage-smoke-test: _check-docker
	bash testing/scripts/prod-compose-smoke.sh
