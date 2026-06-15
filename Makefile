SERVER_ADDR ?= :8080
API_PROXY_TARGET ?= http://127.0.0.1:8080
FRONTEND_HOST ?= 127.0.0.1
FRONTEND_PORT ?= 5173
ENV_FILE ?= .env
MIGRATIONS_DIR ?= server/migrations

.PHONY: help dev backend frontend migrate build test

help:
	@printf "Targets:\n"
	@printf "  make dev       Run backend and frontend together\n"
	@printf "  make backend   Run the Go API only\n"
	@printf "  make frontend  Run the Vite frontend only\n"
	@printf "  make migrate   Apply SQL migrations using DATABASE_URL\n"
	@printf "  make build     Build the frontend\n"
	@printf "  make test      Run backend and frontend checks\n"

dev:
	@printf "Starting backend on %s and frontend on http://%s:%s\n" "$(SERVER_ADDR)" "$(FRONTEND_HOST)" "$(FRONTEND_PORT)"
	@trap 'kill "$$server_pid" "$$frontend_pid" 2>/dev/null' INT TERM EXIT; \
	HTTP_ADDR="$(SERVER_ADDR)" go run ./server/cmd/api & server_pid=$$!; \
	cd frontend && VITE_API_PROXY_TARGET="$(API_PROXY_TARGET)" npm run dev -- --host "$(FRONTEND_HOST)" --port "$(FRONTEND_PORT)" & frontend_pid=$$!; \
	wait $$server_pid $$frontend_pid

backend:
	HTTP_ADDR="$(SERVER_ADDR)" go run ./server/cmd/api

frontend:
	cd frontend && VITE_API_PROXY_TARGET="$(API_PROXY_TARGET)" npm run dev -- --host "$(FRONTEND_HOST)" --port "$(FRONTEND_PORT)"

migrate:
	@if [ -f "$(ENV_FILE)" ]; then set -a; . "$(ENV_FILE)"; set +a; fi; \
	if [ -z "$$DATABASE_URL" ]; then \
		printf "DATABASE_URL is required. Set it in the environment or %s.\n" "$(ENV_FILE)" >&2; \
		exit 1; \
	fi; \
	for file in "$(MIGRATIONS_DIR)"/*.sql; do \
		if [ ! -e "$$file" ]; then \
			printf "No migration files found in %s.\n" "$(MIGRATIONS_DIR)" >&2; \
			exit 1; \
		fi; \
		printf "Applying %s\n" "$$file"; \
		psql "$$DATABASE_URL" -v ON_ERROR_STOP=1 --single-transaction -f "$$file"; \
	done

build:
	cd frontend && npm run build

test:
	go test ./server/...
	cd frontend && npm run build
