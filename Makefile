COMPOSE = docker compose
DEV = $(COMPOSE) -p serpentmaster-dev -f compose.yaml -f compose.dev.yaml

.PHONY: dev dev-down dev-rebuild prod prod-down migrate sqlc api-types test format

dev:
	$(DEV) up --build

dev-down:
	$(DEV) down

dev-rebuild:
	$(DEV) restart app

prod:
	$(COMPOSE) up --build -d

prod-down:
	$(COMPOSE) down

migrate:
	$(DEV) run --rm app go run ./cmd/server migrate up

sqlc:
	$(DEV) run --rm --no-deps app go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.30.0 generate

api-types:
	$(DEV) run --rm --no-deps app sh -ec 'go run ./cmd/server openapi > openapi.json.tmp && mv openapi.json.tmp openapi.json'
	$(DEV) run --rm --no-deps frontend sh -ec 'pnpm install --frozen-lockfile && pnpm api:generate'

test:
	$(DEV) run --rm --no-deps app go test ./...
	$(DEV) run --rm --no-deps frontend sh -ec 'pnpm install --frozen-lockfile && pnpm typecheck'

format:
	$(DEV) run --rm --no-deps app gofmt -w cmd internal migrations
