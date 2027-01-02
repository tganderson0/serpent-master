package server

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"serpentmaster/internal/auth"
	"serpentmaster/internal/database/generated"
	"serpentmaster/internal/jellyfin"
	"serpentmaster/internal/workspace"
	"serpentmaster/migrations"
)

func TestAuthPostgres(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set TEST_DATABASE_URL to a PostgreSQL test database")
	}
	ctx := t.Context()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	gooseProvider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.Files)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := gooseProvider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	sessions, closeSessions := auth.NewSessions(pool, logger, time.Hour, time.Minute, true)
	defer closeSessions()
	accounts, err := auth.New(generated.New(pool), sessions, logger, true)
	if err != nil {
		t.Fatal(err)
	}
	router := Router(pool.Ping, nil, accounts, workspace.New(pool, accounts, logger), nil)
	username := "test_" + strings.ToLower(rand.Text()[:15])
	defer pool.Exec(context.Background(), "DELETE FROM users WHERE username = $1", username)
	password := "long integration password"
	credentials := func(name, secret string) string {
		data, err := json.Marshal(map[string]string{"username": name, "password": secret})
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}

	call := func(router http.Handler, method, path, body string, cookie *http.Cookie, want int) *httptest.ResponseRecorder {
		t.Helper()
		if !strings.HasPrefix(path, "/") {
			path = "/auth/" + path
		}
		req := httptest.NewRequest(method, "https://app.example.com/api/v1"+path, strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		result := httptest.NewRecorder()
		router.ServeHTTP(result, req)
		if result.Code != want {
			t.Fatalf("%s %s status %d, want %d: %s", method, path, result.Code, want, result.Body)
		}
		return result
	}
	call(router, "GET", "me", "", nil, 401)
	call(router, "POST", "register", credentials(username, password), nil, 201)
	call(router, "POST", "register", credentials(strings.ToUpper(username), password), nil, 409)

	invalid := call(router, "POST", "login", credentials(username, "wrong password"), nil, 401)
	missing := call(router, "POST", "login", credentials(username+"_missing", "wrong password"), nil, 401)
	if invalid.Body.String() != missing.Body.String() {
		t.Fatal("invalid login response differs for an unknown username")
	}

	const malformed = `{"password":"secret-marker",`
	if result := call(router, "POST", "login", malformed, nil, 400); strings.Contains(result.Body.String(), "secret-marker") {
		t.Fatal("malformed credential response included the submitted password")
	}

	login := call(router, "POST", "login", credentials(strings.ToUpper(username), password), nil, 200)
	cookies := login.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("got %d login cookies, want one", len(cookies))
	}
	first := cookies[0]
	if first.Name != "__Host-serpentmaster_session" || !first.HttpOnly || !first.Secure || first.SameSite != http.SameSiteLaxMode ||
		first.Path != "/" || first.Domain != "" || first.MaxAge <= 0 {
		t.Fatal("unexpected production cookie attributes")
	}

	me := call(router, "GET", "me", "", first, 200)
	if !strings.Contains(me.Body.String(), username) || strings.Contains(me.Body.String(), "password_hash") {
		t.Fatal("current-user response contains unexpected fields")
	}

	next := call(router, "POST", "login", credentials(username, password), first, 200).Result().Cookies()[0]
	if next.Value == first.Value {
		t.Fatal("re-authentication did not renew session token")
	}
	call(router, "GET", "me", "", first, 401)
	call(router, "GET", "me", "", next, 200)

	// Workspace writes and references must stay within the signed-in account.
	{
		other := "test_" + strings.ToLower(rand.Text()[:15])
		defer pool.Exec(context.Background(), "DELETE FROM users WHERE username = $1", other)
		otherAccounts, err := auth.New(generated.New(pool), sessions, logger, true)
		if err != nil {
			t.Fatal(err)
		}
		otherAuthRouter := Router(pool.Ping, nil, otherAccounts, nil, nil)
		call(otherAuthRouter, "POST", "register", credentials(other, password), nil, 201)
		otherCookie := call(otherAuthRouter, "POST", "login", credentials(other, password), nil, 200).Result().Cookies()[0]

		// Jellyfin credentials, media lookups, and streams are scoped to the owning account.
		{
			const songID = "11111111111111111111111111111111"
			const playlistID = "22222222222222222222222222222222"
			const jellyfinUserID = "33333333333333333333333333333333"
			const albumID = "44444444444444444444444444444444"
			const coverPNG = "\x89PNG\r\n\x1a\n"
			const token = "fake-jellyfin-access-token"
			const loginPath = "/jellyfin/Users/AuthenticateByName"
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Path == loginPath && r.Method == http.MethodPost {
					var credentials struct{ Username, Pw string }
					if json.NewDecoder(r.Body).Decode(&credentials) != nil || credentials.Username != "listener" || credentials.Pw != "fixture-password" {
						w.WriteHeader(http.StatusUnauthorized)
						return
					}
					json.NewEncoder(w).Encode(map[string]any{"AccessToken": token, "User": map[string]string{"Id": jellyfinUserID}})
					return
				}
				if !strings.Contains(r.Header.Get("Authorization"), `Token="`+token+`"`) {
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				query := r.URL.Query()
				song := map[string]any{"Id": songID, "Name": "Test song", "Type": "Audio", "Path": "/music/fixture.mp3"}
				playlist := map[string]any{"Id": playlistID, "Name": "Test playlist", "Type": "Playlist"}
				if query.Get("enableImages") == "true" {
					song["AlbumId"] = albumID
					song["AlbumPrimaryImageTag"] = "album-cover"
					playlist["ImageTags"] = map[string]string{"Primary": "playlist-cover"}
				}
				switch r.URL.Path {
				case "/jellyfin/Items", "/jellyfin/Playlists/" + playlistID + "/Items":
					if query.Get("userId") != jellyfinUserID {
						t.Error("library request missing user scope")
					}
					items := []map[string]any{song}
					if r.URL.Path == "/jellyfin/Items" {
						switch query.Get("ids") {
						case "":
							items = append(items, playlist)
						case songID:
							if query.Get("fields") != "Path" {
								t.Error("stream lookup did not verify the media path")
							}
						case playlistID:
							if query.Get("includeItemTypes") == "Audio,Playlist" {
								items = []map[string]any{playlist}
							} else {
								items = []map[string]any{}
							}
						default:
							items = []map[string]any{}
						}
					}
					json.NewEncoder(w).Encode(map[string]any{"Items": items, "TotalRecordCount": len(items)})
				case "/jellyfin/Items/" + albumID + "/Images/Primary", "/jellyfin/Items/" + playlistID + "/Images/Primary":
					if query.Get("maxWidth") != "192" || query.Get("maxHeight") != "192" {
						t.Error("cover request missing thumbnail dimensions")
					}
					w.Header().Set("Content-Type", "image/png")
					w.Write([]byte(coverPNG))
				case "/jellyfin/Audio/" + songID + "/stream":
					if r.Header.Get("Range") != "bytes=0-6" || query.Get("static") != "true" {
						t.Error("stream request did not forward the range or request direct play")
					}
					w.Header().Set("Content-Type", "audio/mpeg")
					w.Header().Set("Content-Range", "bytes 0-6/9")
					w.WriteHeader(http.StatusPartialContent)
					w.Write([]byte("fixture"))
				default:
					http.NotFound(w, r)
				}
			}))
			defer upstream.Close()
			music, err := jellyfin.New(generated.New(pool), accounts, upstream.URL+"/jellyfin")
			if err != nil {
				t.Fatal(err)
			}
			musicRouter := Router(pool.Ping, nil, accounts, nil, music)
			connectBody := func(server string) string {
				encoded, err := json.Marshal(map[string]string{"server_url": server, "username": "listener", "password": "fixture-password"})
				if err != nil {
					t.Fatal(err)
				}
				return string(encoded)
			}
			call(musicRouter, "GET", "/jellyfin", "", nil, 401)
			call(musicRouter, "PUT", "/jellyfin", connectBody(upstream.URL), next, 400)
			result := call(musicRouter, "PUT", "/jellyfin", connectBody(upstream.URL+"/jellyfin"), next, 200)
			if strings.Contains(result.Body.String(), token) || strings.Contains(result.Body.String(), "fixture-password") {
				t.Fatal("connection response leaked credentials")
			}
			call(musicRouter, "GET", "/jellyfin/tracks", "", otherCookie, 409)
			result = call(musicRouter, "GET", "/jellyfin/tracks", "", next, 200)
			if !strings.Contains(result.Body.String(), "Test song") || !strings.Contains(result.Body.String(), "Test playlist") ||
				strings.Contains(result.Body.String(), "/music/") {
				t.Fatalf("unexpected library response: %s", result.Body)
			}
			call(musicRouter, "GET", "/jellyfin/playlists/"+playlistID+"/tracks", "", next, 200)
			call(musicRouter, "GET", "/jellyfin/tracks/"+playlistID+"/audio", "", next, 404)

			for _, id := range []string{songID, playlistID} {
				path := "/jellyfin/media/" + id + "/cover"
				call(musicRouter, "GET", path, "", otherCookie, 409)
				response := call(musicRouter, "GET", path, "", next, 200)
				if response.Header().Get("Content-Type") != "image/png" || response.Body.String() != coverPNG {
					t.Fatalf("unexpected cover response: %v %q", response.Header(), response.Body.String())
				}
			}
			call(musicRouter, "GET", "/jellyfin/media/"+albumID+"/cover", "", next, 404)

			audioPath := "/jellyfin/tracks/" + songID + "/audio"
			call(musicRouter, "GET", audioPath, "", otherCookie, 409)
			req := httptest.NewRequest("GET", "https://app.example.com/api/v1"+audioPath, nil)
			req.AddCookie(next)
			req.Header.Set("Range", "bytes=0-6")
			audio := httptest.NewRecorder()
			musicRouter.ServeHTTP(audio, req)
			if audio.Code != 206 || audio.Body.String() != "fixture" || audio.Header().Get("Content-Range") != "bytes 0-6/9" {
				t.Fatalf("unexpected stream response: %d %v %s", audio.Code, audio.Header(), audio.Body)
			}
			call(musicRouter, "DELETE", "/jellyfin", "", otherCookie, 204)
			call(musicRouter, "GET", "/jellyfin/tracks", "", next, 200)
			call(musicRouter, "DELETE", "/jellyfin", "", next, 204)
			call(musicRouter, "GET", "/jellyfin/tracks", "", next, 409)
		}

		decode := func(response *httptest.ResponseRecorder) map[string]any {
			t.Helper()
			var data map[string]any
			if err := json.Unmarshal(response.Body.Bytes(), &data); err != nil {
				t.Fatal(err)
			}
			return data
		}
		encode := func(data map[string]any) string {
			t.Helper()
			body, err := json.Marshal(data)
			if err != nil {
				t.Fatal(err)
			}
			return string(body)
		}

		call(router, "GET", "/workspace", "", nil, 401)
		root := decode(call(router, "POST", "/folders", `{"name":"Notes"}`, next, 201))
		childBody := encode(map[string]any{"name": "Meeting notes", "parent_id": root["id"]})
		call(router, "POST", "/folders", childBody, otherCookie, 404)
		child := decode(call(router, "POST", "/folders", childBody, next, 201))
		createBody := encode(map[string]any{"title": "Draft", "folder_id": child["id"]})
		call(router, "POST", "/pages", createBody, otherCookie, 404)
		page := decode(call(router, "POST", "/pages", createBody, next, 201))
		id, ok := page["id"].(string)
		if !ok || id == "" || page["folder_id"] != child["id"] {
			t.Fatalf("unexpected created page: %v", page)
		}
		path := "/pages/" + id
		const markdown = "# Meeting notes\n\n:::callout\nRemember this.\n:::\n"
		update := encode(map[string]any{
			"title": "Meeting notes", "folder_id": root["id"], "markdown": markdown, "revision": page["revision"],
		})
		call(router, "GET", path, "", otherCookie, 404)
		call(router, "PUT", path, update, otherCookie, 404)
		call(router, "PUT", path, update, next, 200)
		call(router, "PUT", path, update, next, 409)
		reopened := decode(call(router, "GET", path, "", next, 200))
		if reopened["markdown"] != markdown || reopened["title"] != "Meeting notes" || reopened["folder_id"] != root["id"] || reopened["revision"] != float64(2) {
			t.Fatalf("unexpected reopened page: %v", reopened)
		}
		index := call(router, "GET", "/workspace", "", next, 200).Body.String()
		if !strings.Contains(index, id) || !strings.Contains(index, child["id"].(string)) || strings.Contains(index, "Remember this") {
			t.Fatalf("unexpected workspace index: %s", index)
		}
		empty := call(router, "GET", "/workspace", "", otherCookie, 200).Body.String()
		if !strings.Contains(empty, `"folders":[]`) || !strings.Contains(empty, `"pages":[]`) {
			t.Fatalf("unexpected workspace for other account: %s", empty)
		}

		archive := encode(map[string]any{"archived": true, "revision": reopened["revision"]})
		call(router, "PUT", path+"/archive", archive, nil, 401)
		call(router, "PUT", path+"/archive", archive, otherCookie, 404)
		archived := decode(call(router, "PUT", path+"/archive", archive, next, 200))
		if archived["archived"] != true || archived["revision"] != float64(3) {
			t.Fatalf("unexpected archived page: %v", archived)
		}
		archiveIndex := decode(call(router, "GET", "/workspace", "", next, 200))
		activePages := archiveIndex["pages"].([]any)
		archivedPages := archiveIndex["archived_pages"].([]any)
		if len(activePages) != 0 || len(archivedPages) != 1 || archivedPages[0].(map[string]any)["id"] != id {
			t.Fatalf("unexpected archive index: %v", archiveIndex)
		}
		otherIndex := decode(call(router, "GET", "/workspace", "", otherCookie, 200))
		if len(otherIndex["archived_pages"].([]any)) != 0 {
			t.Fatalf("archive leaked to another account: %v", otherIndex)
		}
		call(router, "PUT", path+"/archive", archive, next, 409)
		call(router, "PUT", path, encode(map[string]any{
			"title": "Archived edit", "folder_id": archived["folder_id"], "markdown": "Changed", "revision": archived["revision"],
		}), next, 409)
		call(router, "DELETE", path+"?revision=3", "", otherCookie, 404)
		call(router, "DELETE", path+"?revision=2", "", next, 409)

		restore := encode(map[string]any{"archived": false, "revision": archived["revision"]})
		restored := decode(call(router, "PUT", path+"/archive", restore, next, 200))
		if restored["archived"] != false || restored["revision"] != float64(4) ||
			restored["markdown"] != markdown || restored["title"] != reopened["title"] || restored["folder_id"] != reopened["folder_id"] {
			t.Fatalf("unexpected restored page: %v", restored)
		}
		restoredIndex := decode(call(router, "GET", "/workspace", "", next, 200))
		if len(restoredIndex["pages"].([]any)) != 1 || len(restoredIndex["archived_pages"].([]any)) != 0 {
			t.Fatalf("unexpected restored index: %v", restoredIndex)
		}
		call(router, "DELETE", path+"?revision=4", "", next, 204)
		call(router, "GET", path, "", next, 404)
		call(router, "PUT", path+"/archive", restore, next, 404)
		if deletedIndex := call(router, "GET", "/workspace", "", next, 200).Body.String(); strings.Contains(deletedIndex, id) {
			t.Fatalf("deleted page still listed: %s", deletedIndex)
		}

		childID := child["id"].(string)
		rootPath := "/folders/" + root["id"].(string)
		newChildPage := func(title string) string {
			body := encode(map[string]any{"title": title, "folder_id": childID})
			return decode(call(router, "POST", "/pages", body, next, 201))["id"].(string)
		}
		activeID := newChildPage("Active notes")
		archivedID := newChildPage("Archived notes")
		call(router, "PUT", "/pages/"+archivedID+"/archive", `{"archived":true,"revision":1}`, next, 200)
		renamePagePath := "/pages/" + archivedID + "/name"
		renamePageBody := `{"title":"Renamed notes","revision":2}`
		call(router, "PUT", renamePagePath, renamePageBody, otherCookie, 404)
		renamedPage := decode(call(router, "PUT", renamePagePath, renamePageBody, next, 200))
		if renamedPage["title"] != "Renamed notes" || renamedPage["archived"] != true ||
			renamedPage["folder_id"] != childID || renamedPage["revision"] != float64(3) {
			t.Fatalf("unexpected renamed page: %v", renamedPage)
		}
		call(router, "PUT", renamePagePath, renamePageBody, next, 409)
		call(router, "PUT", rootPath+"/name", `{"name":"Renamed folder"}`, otherCookie, 404)
		call(router, "PUT", rootPath+"/archive", `{"archived":true}`, otherCookie, 404)
		call(router, "DELETE", rootPath, "", otherCookie, 404)
		archivedFolder := decode(call(router, "PUT", rootPath+"/archive", `{"archived":true}`, next, 200))
		if archivedFolder["archived"] != true {
			t.Fatalf("unexpected archived folder: %v", archivedFolder)
		}
		renamedFolder := decode(call(router, "PUT", rootPath+"/name", `{"name":"Renamed folder"}`, next, 200))
		if renamedFolder["name"] != "Renamed folder" || renamedFolder["archived"] != true {
			t.Fatalf("unexpected renamed folder: %v", renamedFolder)
		}
		call(router, "PUT", "/folders/"+childID+"/name", `{"name":"Hidden child"}`, next, 404)
		call(router, "PUT", renamePagePath, `{"title":"Hidden page","revision":3}`, next, 404)
		folderArchiveIndex := call(router, "GET", "/workspace", "", next, 200).Body.String()
		for _, hiddenID := range []string{childID, activeID, archivedID} {
			if strings.Contains(folderArchiveIndex, hiddenID) {
				t.Fatalf("archived folder contents still listed: %s", folderArchiveIndex)
			}
		}
		call(router, "GET", "/pages/"+activeID, "", next, 404)
		call(router, "POST", "/pages", createBody, next, 404)
		call(router, "POST", "/folders", childBody, next, 404)
		call(router, "DELETE", "/folders/"+childID, "", next, 404)

		call(router, "PUT", rootPath+"/archive", `{"archived":false}`, next, 200)
		restoredActive := decode(call(router, "GET", "/pages/"+activeID, "", next, 200))
		restoredArchived := decode(call(router, "GET", "/pages/"+archivedID, "", next, 200))
		if restoredActive["folder_id"] != childID || restoredActive["archived"] != false ||
			restoredArchived["folder_id"] != childID || restoredArchived["archived"] != true {
			t.Fatalf("restoring folder changed its pages: %v, %v", restoredActive, restoredArchived)
		}
		call(router, "PUT", rootPath+"/archive", `{"archived":true}`, next, 200)
		call(router, "DELETE", rootPath, "", next, 204)
		call(router, "PUT", rootPath+"/archive", `{"archived":false}`, next, 404)
		call(router, "GET", "/pages/"+activeID, "", next, 404)
		call(router, "GET", "/pages/"+archivedID, "", next, 404)
		var remaining int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM folders WHERE id = $1", childID).Scan(&remaining); err != nil || remaining != 0 {
			t.Fatalf("subfolder still present after permanent delete: count %d, error %v", remaining, err)
		}

		// Reordering is persisted, scoped to the owner, and independent of page contents.
		firstFolder := decode(call(router, "POST", "/folders", `{"name":"Alpha"}`, next, 201))["id"].(string)
		secondFolder := decode(call(router, "POST", "/folders", `{"name":"Zulu"}`, next, 201))["id"].(string)
		reorder := func(kind, item string, source, destination any, ids []string, cookie *http.Cookie, status int) *httptest.ResponseRecorder {
			t.Helper()
			return call(router, "PUT", "/workspace/order", encode(map[string]any{
				"kind": kind, "item_id": item, "source_id": source, "destination_id": destination, "item_ids": ids,
			}), cookie, status)
		}
		assertOrder := func(key, first, second string) {
			t.Helper()
			index := decode(call(router, "GET", "/workspace", "", next, 200))
			items := index[key].([]any)
			if len(items) != 2 || items[0].(map[string]any)["id"] != first || items[1].(map[string]any)["id"] != second {
				t.Fatalf("unexpected %s order: %v", key, items)
			}
		}
		reorder("folder", secondFolder, nil, nil, []string{secondFolder, firstFolder}, next, 200)
		assertOrder("folders", secondFolder, firstFolder)

		firstPage := decode(call(router, "POST", "/pages", encode(map[string]any{"title": "Alpha", "folder_id": firstFolder}), next, 201))["id"].(string)
		secondPage := decode(call(router, "POST", "/pages", encode(map[string]any{"title": "Zulu", "folder_id": firstFolder}), next, 201))["id"].(string)
		call(router, "PUT", "/pages/"+secondPage, encode(map[string]any{
			"title": "Zulu", "folder_id": firstFolder, "markdown": markdown, "revision": 1,
		}), next, 200)
		pageOrder := []string{secondPage, firstPage}
		reorder("page", secondPage, firstFolder, firstFolder, pageOrder, nil, 401)
		reorder("page", secondPage, firstFolder, firstFolder, pageOrder, otherCookie, 409)
		reorder("page", secondPage, firstFolder, firstFolder, []string{secondPage, secondPage}, next, 409)
		reorder("page", secondPage, firstFolder, firstFolder, pageOrder, next, 200)
		assertOrder("pages", secondPage, firstPage)

		foreignFolder := decode(call(router, "POST", "/folders", `{"name":"Foreign folder"}`, otherCookie, 201))["id"]
		reorder("page", secondPage, firstFolder, foreignFolder, []string{secondPage}, next, 409)
		reorder("page", secondPage, firstFolder, secondFolder, []string{secondPage}, next, 200)
		reorder("page", secondPage, firstFolder, nil, []string{secondPage}, next, 409)
		movedPage := decode(call(router, "GET", "/pages/"+secondPage, "", next, 200))
		if movedPage["folder_id"] != secondFolder || movedPage["markdown"] != markdown || movedPage["revision"] != float64(3) {
			t.Fatalf("unexpected moved page: %v", movedPage)
		}
		reorder("page", secondPage, secondFolder, nil, []string{secondPage, secondFolder, firstFolder}, next, 200)
		topLevel := decode(call(router, "GET", "/workspace", "", next, 200))
		if topLevel["pages"].([]any)[0].(map[string]any)["sort_order"] != float64(1) ||
			topLevel["folders"].([]any)[0].(map[string]any)["sort_order"] != float64(2) ||
			topLevel["folders"].([]any)[1].(map[string]any)["sort_order"] != float64(3) {
			t.Fatalf("top-level page and folders do not share an order: %v", topLevel)
		}
		if rootPage := decode(call(router, "GET", "/pages/"+secondPage, "", next, 200)); rootPage["folder_id"] != nil {
			t.Fatalf("expected a top-level page: %v", rootPage)
		}

		// Moving a folder keeps its subtree and rejects cycles, stale sources, and foreign destinations.
		nestedFolder := decode(call(router, "POST", "/folders", encode(map[string]any{
			"name": "Nested", "parent_id": secondFolder,
		}), next, 201))["id"].(string)
		reorder("folder", secondFolder, nil, firstFolder, []string{firstPage, secondFolder}, next, 200)
		reorder("folder", firstFolder, nil, nestedFolder, []string{firstFolder}, next, 409)
		reorder("folder", secondFolder, nil, foreignFolder, []string{secondFolder}, next, 409)
		reorder("folder", secondFolder, firstFolder, foreignFolder, []string{secondFolder}, next, 409)
		indexAfterMove := decode(call(router, "GET", "/workspace", "", next, 200))
		parentOf := func(id string) any {
			t.Helper()
			for _, value := range indexAfterMove["folders"].([]any) {
				folder := value.(map[string]any)
				if folder["id"] == id {
					return folder["parent_id"]
				}
			}
			t.Fatalf("folder missing after move: %s", id)
			return nil
		}
		if parentOf(secondFolder) != firstFolder || parentOf(nestedFolder) != secondFolder {
			t.Fatalf("folder move did not preserve the subtree: %v", indexAfterMove["folders"])
		}
		reorder("folder", secondFolder, firstFolder, nil, []string{firstFolder, secondPage, secondFolder}, next, 200)
		indexAfterMove = decode(call(router, "GET", "/workspace", "", next, 200))
		if parentOf(secondFolder) != nil || parentOf(nestedFolder) != secondFolder {
			t.Fatalf("folder move to top level did not preserve the subtree: %v", indexAfterMove["folders"])
		}
		// Reordering the folder around the page shares ranks without changing the page revision.
		reorder("folder", secondFolder, nil, nil, []string{firstFolder, secondFolder}, next, 409)
		reorder("folder", secondFolder, nil, nil, []string{firstFolder, secondFolder, secondPage}, next, 200)
		if page := decode(call(router, "GET", "/pages/"+secondPage, "", next, 200)); page["sort_order"] != float64(3) || page["revision"] != float64(4) {
			t.Fatalf("unexpected page after mixed reorder: %v", page)
		}

		// Shares are scoped to accounts and inherited by future descendants.
		{
			third := "test_" + strings.ToLower(rand.Text()[:15])
			defer pool.Exec(context.Background(), "DELETE FROM users WHERE username = $1", third)
			call(otherAuthRouter, "POST", "register", credentials(third, password), nil, 201)
			thirdCookie := call(otherAuthRouter, "POST", "login", credentials(third, password), nil, 200).Result().Cookies()[0]

			shareFolder := "/shares/folder/" + firstFolder
			sharePage := "/shares/page/" + secondPage
			secondPath := "/pages/" + secondPage
			grant := func(target, name, role string) string {
				return decode(call(router, "POST", target, encode(map[string]any{
					"username": name, "role": role,
				}), next, 201))["id"].(string)
			}
			redeem := func(id string, cookie *http.Cookie, status int) {
				call(router, "POST", "/shares/redeem", encode(map[string]any{"token": id}), cookie, status)
			}
			access := func(path string, cookie *http.Cookie, role string) {
				if page := decode(call(router, "GET", path, "", cookie, 200)); page["access"] != role {
					t.Fatalf("got access %v, want %s", page["access"], role)
				}
			}

			call(router, "POST", shareFolder, `{"role":"view"}`, otherCookie, 404)
			folderGrant := grant(shareFolder, strings.ToUpper(other), "view")
			futureFolder := decode(call(router, "POST", "/folders", encode(map[string]any{
				"parent_id": firstFolder, "name": "Future folder",
			}), next, 201))["id"].(string)
			futurePage := decode(call(router, "POST", "/pages", encode(map[string]any{
				"folder_id": futureFolder, "title": "Future page",
			}), next, 201))["id"].(string)
			futurePath := "/pages/" + futurePage
			access(futurePath, otherCookie, "view")
			update := func(folder any, revision int) string {
				return encode(map[string]any{"folder_id": folder, "revision": revision, "markdown": "Shared text", "title": "Shared page"})
			}
			call(router, "PUT", futurePath, update(futureFolder, 1), otherCookie, 403)
			viewIndex := decode(call(router, "GET", "/workspace", "", otherCookie, 200))
			var found bool
			for _, value := range viewIndex["shared_items"].([]any) {
				item := value.(map[string]any)
				if item["id"] == futurePage {
					found = item["parent_id"] == futureFolder && item["can_edit"] == false
				}
			}
			if !found {
				t.Fatalf("missing inherited share: %v", viewIndex)
			}

			if got := grant(shareFolder, other, "edit"); got != folderGrant {
				t.Fatal("changing a direct share should update its existing grant")
			}
			access(futurePath, otherCookie, "edit")
			call(router, "PUT", futurePath, update(nil, 1), otherCookie, 403)
			call(router, "PUT", futurePath, update(futureFolder, 1), otherCookie, 200)
			call(router, "PUT", futurePath, update(futureFolder, 1), otherCookie, 409)
			call(router, "GET", "/shares/page/"+futurePage, "", otherCookie, 404)
			call(router, "DELETE", futurePath+"?revision=2", "", otherCookie, 404)

			invite := decode(call(router, "POST", sharePage, encode(map[string]any{
				"role": "view", "single_use": true, "expires_at": time.Now().Add(time.Hour),
			}), next, 201))["id"].(string)
			redeem(invite, next, 200) // Existing access does not consume the link.
			redeem(invite, otherCookie, 200)
			redeem(invite, thirdCookie, 404)
			if _, err := pool.Exec(ctx, "UPDATE workspace_shares SET expires_at = now() WHERE id = $1", invite); err != nil {
				t.Fatal(err)
			}
			redeem(invite, otherCookie, 200)
			access(secondPath, otherCookie, "view")
			call(router, "DELETE", sharePage+"/"+invite, "", next, 204)
			call(router, "GET", secondPath, "", otherCookie, 404)

			viewGrant := grant(sharePage, other, "view")
			permissionPath := sharePage + "/" + viewGrant
			call(router, "PUT", permissionPath, `{"role":"edit"}`, otherCookie, 404)
			call(router, "PUT", permissionPath, `{"role":"edit"}`, next, 204)
			access(secondPath, otherCookie, "edit")
			call(router, "PUT", permissionPath, `{"role":"view"}`, next, 204)
			access(secondPath, otherCookie, "view")

			expiredEdit := decode(call(router, "POST", sharePage, encode(map[string]any{
				"role": "edit", "expires_at": time.Now().Add(time.Hour),
			}), next, 201))["id"].(string)
			if _, err := pool.Exec(ctx, "UPDATE workspace_shares SET expires_at = now() WHERE id = $1", expiredEdit); err != nil {
				t.Fatal(err)
			}
			redeem(expiredEdit, otherCookie, 200)
			access(secondPath, otherCookie, "view")

			editInvite := decode(call(router, "POST", sharePage, `{"role":"edit","single_use":true}`, next, 201))["id"].(string)
			redeem(editInvite, otherCookie, 200)
			access(secondPath, otherCookie, "edit")
			redeem(editInvite, thirdCookie, 404)
			call(router, "DELETE", sharePage+"/"+editInvite, "", next, 204)
			access(secondPath, otherCookie, "view")

			unlimited := decode(call(router, "POST", sharePage, `{"role":"edit"}`, next, 201))["id"].(string)
			redeem(unlimited, otherCookie, 200)
			access(secondPath, otherCookie, "edit")
			redeem(unlimited, thirdCookie, 200)
			access(secondPath, thirdCookie, "edit")
			call(router, "GET", sharePage, "", next, 200)

			call(router, "DELETE", shareFolder+"/"+folderGrant, "", next, 204)
			call(router, "GET", futurePath, "", otherCookie, 404)
			folderInvite := decode(call(router, "POST", shareFolder, `{"role":"view"}`, next, 201))["id"].(string)
			redeem(folderInvite, thirdCookie, 200)
			access(futurePath, thirdCookie, "view")
		}

	}

	crossSite := httptest.NewRequest("POST", "https://app.example.com/api/v1/auth/logout", nil)
	crossSite.Header.Set("Origin", "https://other.example")
	crossSite.Header.Set("Sec-Fetch-Site", "cross-site")
	crossSite.AddCookie(next)
	blocked := httptest.NewRecorder()
	router.ServeHTTP(blocked, crossSite)
	if blocked.Code != http.StatusForbidden {
		t.Fatalf("cross-site logout status %d, want 403", blocked.Code)
	}

	logout := call(router, "POST", "logout", "", next, 204)
	if cleared := logout.Result().Cookies(); len(cleared) != 1 || cleared[0].MaxAge >= 0 {
		t.Fatal("logout did not expire the session cookie")
	}
	call(router, "GET", "me", "", next, 401)

	// Revocation affects all sessions of this account, including the caller, but not other accounts.
	revocationAccounts, err := auth.New(generated.New(pool), sessions, logger, true)
	if err != nil {
		t.Fatal(err)
	}
	revocationRouter := Router(pool.Ping, nil, revocationAccounts, nil, nil)
	otherName := "test_" + strings.ToLower(rand.Text()[:15])
	defer pool.Exec(context.Background(), "DELETE FROM users WHERE username = $1", otherName)
	call(revocationRouter, "POST", "register", credentials(otherName, password), nil, 201)
	otherSession := call(revocationRouter, "POST", "login", credentials(otherName, password), nil, 200).Result().Cookies()[0]
	deviceOne := call(revocationRouter, "POST", "login", credentials(username, password), nil, 200).Result().Cookies()[0]
	deviceTwo := call(revocationRouter, "POST", "login", credentials(username, password), nil, 200).Result().Cookies()[0]
	revoked := call(revocationRouter, "POST", "logout-everywhere", "", deviceOne, 204)
	if cleared := revoked.Result().Cookies(); len(cleared) != 1 || cleared[0].MaxAge >= 0 {
		t.Fatal("sign out everywhere did not clear the current cookie")
	}
	call(revocationRouter, "GET", "me", "", deviceOne, 401)
	call(revocationRouter, "GET", "me", "", deviceTwo, 401)
	call(revocationRouter, "GET", "me", "", otherSession, 200)
	call(revocationRouter, "POST", "logout-everywhere", "", deviceTwo, 401)
	fresh := call(revocationRouter, "POST", "login", credentials(username, password), nil, 200).Result().Cookies()[0]
	call(revocationRouter, "GET", "me", "", fresh, 200)

	expiring := call(router, "POST", "login", credentials(username, password), nil, 200).Result().Cookies()[0]
	hash := sha256.Sum256([]byte(expiring.Value))
	storedToken := base64.RawURLEncoding.EncodeToString(hash[:])
	if result, err := pool.Exec(ctx, "UPDATE sessions SET expiry = NOW() WHERE token = $1", storedToken); err != nil || result.RowsAffected() != 1 {
		t.Fatalf("expire stored session: %v", err)
	}
	call(router, "GET", "me", "", expiring, 401)

	disabled := call(router, "POST", "login", credentials(username, password), nil, 200).Result().Cookies()[0]
	if _, err := pool.Exec(ctx, "UPDATE users SET is_active = FALSE WHERE username = $1", username); err != nil {
		t.Fatal(err)
	}
	call(router, "GET", "me", "", disabled, 401)
	call(router, "POST", "login", credentials(username, password), nil, 401)

	privateAccounts, err := auth.New(generated.New(pool), sessions, logger, false)
	if err != nil {
		t.Fatal(err)
	}
	privateRouter := Router(pool.Ping, nil, privateAccounts, nil, nil)
	call(privateRouter, "POST", "register", credentials(username, password), nil, 403)

	// The second service has a fresh client rate limiter.
	for i := 0; i < 9; i++ {
		call(privateRouter, "POST", "login", credentials(username, "wrong password"), nil, 401)
	}
	call(privateRouter, "POST", "login", credentials(username, "wrong password"), nil, 429)
}
