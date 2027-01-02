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

Production uses secure, host-only session cookies, so access it through HTTPS. Set `REGISTRATION_ENABLED=true` in `.env` before running `make prod` to allow account creation. Restore `false` and rerun `make prod` to close registration after creating accounts. Sessions stay signed in during regular use. Use **Sign out everywhere** in settings to revoke all sessions for your account. Browsers can remove cookies after extended inactivity or when browser data is cleared. Authentication limits use the direct peer IP. Clients behind the same reverse proxy share its limit.

To install Serpentmaster as an app, open the HTTPS site and choose **Install** in a supported browser. On iPhone or iPad, use **Share → Add to Home Screen** in Safari. The installed app opens Serpentmaster in its own window and requires a connection to your server. You can also try installation on the development site using `localhost`.

Go applies pending Goose migrations before serving. Inspect service and health status with `docker compose ps` and logs with `docker compose logs app`. Run `make prod-down` to stop production and retain its data.

## iOS prototype

The native SwiftUI app connects to an existing Serpentmaster server. It supports sign-in, nested folder browsing, and read-only Markdown source. See the [iOS setup and development guide](ios/README.md) for Xcode, simulator, session, and current feature details.

## Desktop prototype

The Wails desktop app connects to an existing Serpentmaster server, including the local dev stack. See the [desktop build and setup guide](desktop/README.md) for macOS, Windows, and Linux.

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

## Sharing and collaboration

Choose **Share** from the page actions menu or the folder’s context menu. Owners can grant **Can view** or **Can edit** by username, or create a link that grants the selected permission to a signed-in account. Single use and expiration are independent settings. Owners can change a recipient’s permission in the sharing dialog. Opening a valid edit link upgrades existing view access. Used or expired links still open the item for recipients who already have access. Revoking a link also revokes grants issued through it.

Shared pages and folders appear under **Shared with me**. Folder access applies to current and future descendants. Owners manage sharing, moves, archives, and deletes. When someone saves a newer version while you’re editing, the next save compares both versions with the one you opened. Independent changes merge automatically. If edits overlap, the resolver lets you choose or edit the affected Markdown before saving.

## D&D Beyond references

The optional **Serpentmaster References** Safari extension shows spell, monster, magic item, and class text inside a page. It uses your existing D&D Beyond session in Safari. You can always open a reference by clicking its title, even without the extension.

### Install locally on macOS

1. Open [the hosted editor](https://docs.serpentsoftheeast.com/editor) in Safari. For local development, start the stack with `make dev` and use [the local editor](http://localhost:5173/editor).
2. In **Safari → Settings → Advanced**, enable **Show features for web developers** if the Developer tab is hidden.
3. In **Safari → Settings → Developer**, click **Add Temporary Extension…** and authenticate if prompted. In the file picker press **Command-Shift-G**, enter the absolute path to this repository’s [safari](safari/) folder, and select that folder. It contains `manifest.json`. Run `pwd` from the repository root and append `/safari` to get the path.
4. In **Safari → Settings → Extensions**, enable **Serpentmaster References**. Grant website access to `docs.serpentsoftheeast.com` and `www.dndbeyond.com`. Grant access to `localhost` if you use the local editor. If Safari asks per site, visit each site and allow the extension from the toolbar. Sign in to D&D Beyond in the same Safari profile.
5. Reload the editor after installing or changing permissions.

Safari removes temporary extensions when you quit Safari or after 24 hours. Repeat step 3 to reinstall. After editing extension files, reload the extension in Settings and refresh the editor.

### Build the macOS app in Xcode

1. From the repository root, run `open SerpentmasterReferences/SerpentmasterReferences.xcodeproj`. The project references the files in `safari/` directly.
2. In **Xcode → Settings → Accounts**, add your Apple Account. Select the project in the navigator and open **Signing & Capabilities** for both the app and extension targets. Leave automatic signing enabled and choose the same development team for both.
3. Select the **SerpentmasterReferences** app scheme and **My Mac**, then press **Command-R**. Keep the built app on your Mac. Rebuild after editing extension files.
4. Disable the temporary copy in Safari and enable the packaged extension. Grant the site permissions from step 4 above, reload the editor and verify that the extension remains enabled after restarting Safari.

A local ad hoc build verifies compilation only. Safari resets permission to run unsigned extensions when it quits. Use a valid development signing identity for both targets and check [Apple’s Safari extension instructions](https://developer.apple.com/documentation/safariservices/running-your-safari-web-extension) if the extension is missing.

### Test a reference

1. In Edit mode, choose **D&D Beyond** from the block menu, paste `https://www.dndbeyond.com/spells/2102-fireball`, click **Add link**, then click **Show inline** while still editing.
2. Wait for the spell fields and description to appear, then click **Save and continue editing** or **Save & publish**. You can close the D&D Beyond tab. Reopen the page in any browser to verify that the card appears without the extension.
3. **Refresh** in Edit mode fetches a replacement snapshot. Save the page to keep it. Changing the URL clears the previous snapshot. **Show inline** in View mode is temporary.

To test class imports, use the [Barbarian class detail link](https://www.dndbeyond.com/classes/2190875-barbarian) in the same flow. The card includes formatted tables, headings, and lists for the class content visible in your Safari session. To format an existing class card, reload the updated Safari extension, click **Refresh** in Edit mode, and save the page.

Spell and magic item descriptions also preserve tables, such as the roll table for [Bag of Beans](https://www.dndbeyond.com/magic-items/9228355-bag-of-beans). Refresh and save existing spell and item cards to capture their tables.

Saving a snapshot includes the reference text, fields, and available monster details in the page’s Markdown and its downloads. Anyone with access to the page or export can read them. The extension uses your browser session and does not request cookies. The extension compresses available monster and magic item artwork into the snapshot. The editor converts artwork to WebP locally, preserving transparency and keeping the original when it is smaller. Conversion runs only on newly captured or refreshed artwork. To replace a previously flattened JPEG, refresh the card in Edit mode and save the page again. Inline D&D Beyond links open in a new tab. Opening a saved card makes no requests to D&D Beyond. Refresh and save older cards once to capture their links. For older snapshots, click **Refresh** in Edit mode, then save the page to embed the artwork. Markdown imports and saved pages have a 16 MiB limit including embedded artwork. Use only a trusted editor instance and avoid private invitation links.

If no tab opens, check the extension is enabled, the editor URL matches exactly, and Safari has granted access. If the tab opens but no card appears, inspect the tab for sign-in prompts, access restrictions, or an unsupported layout. Only detail URLs with numeric IDs are supported. For another trusted deployment, add its exact editor origin in [background.js](safari/background.js) and a corresponding match for the first content script in [manifest.json](safari/manifest.json), then reload the extension. Keep the origin check specific to your server.

## Encounters

In Edit mode, capture D&D Beyond monster cards with **Show inline**, then insert **Encounter** from the block menu. Set counts for the monsters you want and save the page. Each block stores its own lineup of up to 100 creatures in a `::encounter` directive.

In View mode, click **Start encounter** to roll each creature’s initiative and hit points separately. The list runs from highest to lowest initiative. Older cards without explicit initiative use the Dexterity modifier. Cards without hit dice use listed HP. Missing values appear as a dash. Enter a player name and initiative, then click **Add player**. Change a player’s initiative in the list to reorder them. Players have no HP or AC fields, and rerolling monster initiative leaves their rolls alone. You can adjust current HP or reroll individual monsters. Ending the encounter or reloading the page clears the players and rolls and keeps the saved monster lineup.

## YouTube videos

In Edit mode, choose **YouTube** from the block menu, paste a video URL, click **Embed**, then save the page. The Markdown stores only the video ID in a `::youtube` directive. Opening a page with a video loads YouTube’s embedded player, which sends requests to YouTube.

Sign in to YouTube with your Premium account in the same browser profile. Browser cookie restrictions can prevent the player from recognizing your account. Videos play inline and must allow embedding.

## Jellyfin players

Set `JELLYFIN_SERVERS` in `.env` to a comma-separated list of trusted Jellyfin base URLs, such as `https://media.example.com/jellyfin,http://192.168.1.20:8096`. Use URLs reachable from the app container and include Jellyfin's base path if it has one. Restart the Compose deployment to apply the setting. Use HTTPS across untrusted networks because Serpentmaster sends the Jellyfin credentials to this server when connecting.

In the workspace, open **Settings** and sign in to one of the configured Jellyfin servers with your Jellyfin account. Each Serpentmaster account has one connection. The database stores the Jellyfin access token. Disconnecting removes the saved connection from Serpentmaster. Manage Jellyfin-side session revocation in Jellyfin.

In a page's Edit mode, choose **Jellyfin player** from the block menu. Search for a song or playlist, select it, and save the page. The repeat button cycles through Off, Repeat Playlist, and Repeat One. Repeat Playlist starts over after its last song, with a new order if Shuffle is on. Repeat One loops the current song. Open **Playlist songs** to see every track and play one directly. Change Repeat or Shuffle in Edit mode to save the setting, or toggle either during playback. The picker and saved player show album or playlist artwork when Jellyfin provides it. Playback uses browser-supported audio from the connected library. The Markdown stores the item ID, label, kind, and optional repeat and shuffle settings in a `:::jellyfin` directive.
