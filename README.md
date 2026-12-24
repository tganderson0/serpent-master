# Serpentmaster

A Compose-first starter with Go 1.25, Chi, Huma, PostgreSQL, Vue 3, and TypeScript.

## Run locally

Install Docker with Compose v2.24.4 or newer. Then create the local environment file and generate a database password.

```sh
cp .env.example .env
openssl rand -hex 32
```

Paste the generated value into `POSTGRES_PASSWORD` in `.env`. Compose uses the password when initializing each mode's database volume for the first time.

```sh
make dev
# Without Make
docker compose -p serpentmaster-dev -f compose.yaml -f compose.dev.yaml up --build
```

Open [localhost:5173](http://localhost:5173). Vite reloads frontend edits and forwards API requests to Go on the Compose network. Run `make dev-rebuild` after Go changes. Run `make dev-down` to stop development and retain its data.

Choose **Create an account**, register with a username and a password of at least 15 characters, then sign in. Refreshing the page keeps you signed in. Use **Sign out** to end the session. Set `DEV_REGISTRATION_ENABLED=false` in `.env` and rerun `make dev` to disable development registration.

## Run in production

```sh
make prod
# Without Make
docker compose up --build -d
```

The production image runs as a non-root user and embeds the Vue build. The app binds to `127.0.0.1:8080` by default. Use [Caddyfile.example](Caddyfile.example) with Caddy running on the Docker host, replacing the domain and adjusting the upstream port if needed. PostgreSQL stays on the Compose network and stores data in a named volume. The dev and production commands use separate Compose project names and database volumes.

Production uses secure, host-only session cookies, so access it through HTTPS. Set `REGISTRATION_ENABLED=true` in `.env` before running `make prod` to allow account creation. Restore `false` and rerun `make prod` to close registration after creating accounts. Sessions default to a seven-day maximum lifetime and a 24-hour idle timeout. Authentication limits use the direct peer IP. Clients behind the same reverse proxy share its limit.

Go applies pending Goose migrations before serving. Inspect service and health status with `docker compose ps` and logs with `docker compose logs app`. Run `make prod-down` to stop production and retain its data.

## Development commands

Run these through Compose using the Makefile.

| Command | Purpose |
| --- | --- |
| `make migrate` | Apply pending migrations in development |
| `make sqlc` | Generate Go bindings from the SQL queries |
| `make api-types` | Export Huma OpenAPI and regenerate TypeScript types |
| `make test` | Run Go tests and Vue type checking |
| `make format` | Format Go sources |

The API exposes `/api/v1/status`, `/api/docs`, and `/api/openapi.json`. Account endpoints under `/api/v1/auth` provide `POST /register`, `POST /login`, `POST /logout`, `GET /me`, and `GET /options`. The app also exposes `/healthz` for liveness and `/readyz` for database readiness.

Set `TEST_DATABASE_URL` to a dedicated PostgreSQL test database to run `TestAuthPostgres` with `go test ./internal/server`. The test applies migrations and writes test account and session records. Password changes, account administration, and browser test automation are future work.

## YouTube videos

In Edit mode, choose **YouTube** from the block menu, paste a video URL, click **Embed**, then save the page. The Markdown stores only the video ID in a `::youtube` directive. Opening a page with a video loads YouTube’s embedded player, which sends requests to YouTube.

Sign in to YouTube with your Premium account in the same browser profile. Browser cookie restrictions can prevent the player from recognizing your account. Videos play inline and must allow embedding.

## Jellyfin players

Set `JELLYFIN_SERVERS` in `.env` to a comma-separated list of trusted Jellyfin base URLs, such as `https://media.example.com/jellyfin,http://192.168.1.20:8096`. Use URLs reachable from the app container and include Jellyfin's base path if it has one. Restart the Compose deployment to apply the setting. Use HTTPS across untrusted networks because Serpentmaster sends the Jellyfin credentials to this server when connecting.

In the workspace, open **Settings** and sign in to one of the configured Jellyfin servers with your Jellyfin account. Each Serpentmaster account has one connection. The database stores the Jellyfin access token. Disconnecting removes the saved connection from Serpentmaster. Manage Jellyfin-side session revocation in Jellyfin.

In a page's Edit mode, choose **Jellyfin player** from the block menu. Search for a song or playlist, select it, and save the page. The repeat button cycles through Off, Repeat Playlist, and Repeat One. Repeat Playlist starts over after its last song, with a new order if Shuffle is on. Repeat One loops the current song. Open **Playlist songs** to see every track and play one directly. Change Repeat or Shuffle in Edit mode to save the setting, or toggle either during playback. The picker and saved player show album or playlist artwork when Jellyfin provides it. Playback uses browser-supported audio from the connected library. The Markdown stores the item ID, label, kind, and optional repeat and shuffle settings in a `:::jellyfin` directive.
