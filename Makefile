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

.PHONY: desktop-test desktop-mac desktop-windows desktop-linux

desktop-test:
	cd desktop && go test -tags production ./...

desktop-mac:
	mkdir -p desktop/dist/Serpentmaster.app/Contents/MacOS
	cp desktop/Info.plist desktop/dist/Serpentmaster.app/Contents/Info.plist
	cd desktop && go build -tags production -o dist/Serpentmaster.app/Contents/MacOS/Serpentmaster .
	codesign --force --sign - desktop/dist/Serpentmaster.app

desktop-windows:
	cd desktop && go build -tags production -ldflags="-H windowsgui" -o dist/Serpentmaster.exe .

desktop-linux:
	cd desktop && go build -tags production -o dist/serpentmaster .

.PHONY: desktop-mac-universal desktop-downloads

desktop-mac-universal:
	GOARCH=arm64 CGO_ENABLED=1 $(MAKE) desktop-mac
	cp desktop/dist/Serpentmaster.app/Contents/MacOS/Serpentmaster desktop/dist/Serpentmaster-macos-arm64
	cd desktop && GOARCH=amd64 CGO_ENABLED=1 go build -tags production -o dist/Serpentmaster-macos-amd64 .
	lipo -create desktop/dist/Serpentmaster-macos-arm64 desktop/dist/Serpentmaster-macos-amd64 -output desktop/dist/Serpentmaster.app/Contents/MacOS/Serpentmaster
	codesign --force --sign - desktop/dist/Serpentmaster.app
	ditto -c -k --keepParent desktop/dist/Serpentmaster.app desktop/dist/Serpentmaster-macos-universal.zip

desktop-downloads:
	sh desktop/scripts/stage-downloads.sh $(if $(DESKTOP_ARTIFACT_DIR),"$(DESKTOP_ARTIFACT_DIR)")
