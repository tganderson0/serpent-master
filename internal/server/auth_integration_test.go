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
	router := Router(pool.Ping, nil, accounts, workspace.New(generated.New(pool), accounts, logger))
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
		otherAuthRouter := Router(pool.Ping, nil, otherAccounts, nil)
		call(otherAuthRouter, "POST", "register", credentials(other, password), nil, 201)
		otherCookie := call(otherAuthRouter, "POST", "login", credentials(other, password), nil, 200).Result().Cookies()[0]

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
			"title": "Meeting notes", "folder_id": nil, "markdown": markdown, "revision": page["revision"],
		})
		call(router, "GET", path, "", otherCookie, 404)
		call(router, "PUT", path, update, otherCookie, 404)
		call(router, "PUT", path, update, next, 200)
		call(router, "PUT", path, update, next, 409)
		reopened := decode(call(router, "GET", path, "", next, 200))
		if reopened["markdown"] != markdown || reopened["title"] != "Meeting notes" || reopened["folder_id"] != nil || reopened["revision"] != float64(2) {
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
	privateRouter := Router(pool.Ping, nil, privateAccounts, nil)
	call(privateRouter, "POST", "register", credentials(username, password), nil, 403)

	// The second service has a fresh client rate limiter.
	for i := 0; i < 9; i++ {
		call(privateRouter, "POST", "login", credentials(username, "wrong password"), nil, 401)
	}
	call(privateRouter, "POST", "login", credentials(username, "wrong password"), nil, 429)
}
