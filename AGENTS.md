# Serpentmaster

Serpentmaster is a self-hosted web starter. Go, Chi, and Huma serve the JSON API. PostgreSQL holds accounts, sessions, folders, and Markdown pages. Vue 3, TypeScript, Vite, Tailwind CSS v4, Vue Router, and Pinia make up the frontend.

## Run and verify

- Use `make dev` to start the `serpentmaster-dev` Compose project. The UI is at `http://localhost:5173` by default and Vite proxies `/api` to Go. Frontend edits reload automatically. Run `make dev-rebuild` for Go changes and rerun `make dev` for Compose environment changes.
- Use `make prod` for the separate `serpentmaster` project. Its non-root Go image embeds the Vue build. PostgreSQL stays private in both modes. See [README.md](README.md) for Docker, environment setup, and Caddy.
- Use `make test` for Go tests and Vue type checking. The PostgreSQL integration test runs only when `TEST_DATABASE_URL` points to a dedicated test database. It applies the project's migrations. Use an isolated Compose project for integration work that creates or alters test data.
- Keep local secrets in `.env` and document new configuration in `.env.example`. Preserve both Compose modes when changing the build or deployment.

## iOS app

- `ios/` contains the native SwiftUI app, which connects to the existing server API. Open `ios/Serpentmaster.xcodeproj` in Xcode; see [ios/README.md](ios/README.md) for setup, simulator builds, authentication, and current prototype limitations.
- Implement web UI features in the iOS app as well, adapting the experience to iOS. The existing prototype has outstanding parity gaps; account for them when planning and changing features.
- The app saves its session in the device Keychain and calls the server logout endpoint when signing out. Preserve secure session handling and the existing API's account scoping.
- Use `make dev` and `http://localhost:5173` for simulator development. Use an isolated Compose project for test accounts and pages. Build with the `xcodebuild` command documented in the iOS README.

## Desktop app

- `desktop/` is a separate Go module for the Wails shell. It loads the Vue UI from the configured Serpentmaster server and uses that server's same-origin API and session cookies. Deploy shared frontend and backend updates to the server. Desktop binaries only need a new release for changes to the shell, its dependencies, or packaging. The prototype has no automatic desktop updater. The public browser-only download page is at `/download`. The hosted image includes the published packages from `frontend/public/desktop-builds/`. When releasing a new desktop shell, refresh and commit those packages and their manifest with `make desktop-downloads`. Use the universal Mac package for both Apple Silicon and Intel.
- Use the local dev stack for desktop development and smoke tests. Start it with `make dev` and connect the desktop app to `http://localhost:5173` by default. Use an isolated Compose project when creating test accounts or pages. The shell accepts plain HTTP only for loopback addresses.
- Run `make desktop-test` for the desktop setup tests. Use `make desktop-mac`, `make desktop-windows`, or `make desktop-linux` to build the native shell. See [desktop/README.md](desktop/README.md) for prerequisites and [.github/workflows/desktop.yml](.github/workflows/desktop.yml) for CI builds.

## Where to make changes

- `cmd/server` owns configuration, pool setup, migrations, and shutdown. `internal/server` owns routing and the production history fallback. Unknown API paths must return an HTTP error.
- `internal/auth` implements username/password authentication and PostgreSQL-backed SCS sessions. Use Argon2id for password storage. Account IDs are UUIDs and usernames are case-insensitive. Keep secrets out of validation errors, logs, and JavaScript storage.
- Update `migrations/` with new Goose migrations and `queries/` with explicit parameterized SQL. Run `make sqlc` to regenerate `internal/database/generated/`.
- Define API operations in Go, then run `make api-types` to update `openapi.json` and `frontend/src/api.ts`. Keep both generated outputs in sync with the endpoint definitions. The frontend uses same-origin Fetch and the generated types.
- Public registration is enabled by default in development and opt-in in production. Production uses HTTPS and a Secure, HttpOnly, SameSite=Lax host-only cookie. Use Go's cross-origin protection and do not trust forwarded client addresses unless a trusted proxy policy has been implemented.

Registration, login, logout, and current-user lookup are implemented. Account administration, password changes and resets, and account-wide session revocation are future work. Keep authentication independent of external identity or email services.

## Workspace and Markdown

- The signed-in workspace is at `/editor`. Pages can be opened directly at `/editor/:pageId`. Folders can be nested. Pages can be renamed and moved from the editor.
- `internal/workspace` owns the workspace API. Scope every workspace query to the authenticated account. The composite foreign keys enforce same-owner folder relationships. Page updates include the last-read revision and return HTTP 409 on stale writes.
- `frontend/src/Workspace.vue` owns folder navigation and page loading. `frontend/src/Editor.vue` uses Milkdown Crepe (ProseMirror) for formatted editing and Markdown shortcuts. Pages open in read-only View mode. Use the pencil button to edit. Edits autosave to PostgreSQL after a short pause by default. The per-account browser preference is in Profile & settings, and manual saves are available. Markdown files can be opened and downloaded.
- `frontend/src/callout.ts` defines the Callout node using Milkdown Kit and `remark-directive`. Keep parsing and serialization paired when adding custom nodes, and check that a block survives a save and reopen. Callouts persist as `:::callout` directives.
- Whenever you add, change, or remove a keyboard shortcut, update the Keyboard Shortcuts help page (`/help/keyboard-shortcuts`, defined in `frontend/src/EditorHelp.vue`) in the same change.
