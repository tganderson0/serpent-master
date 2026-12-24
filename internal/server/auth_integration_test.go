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
	router := Router(pool.Ping, nil, accounts)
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
		req := httptest.NewRequest(method, "https://app.example.com/api/v1/auth/"+path, strings.NewReader(body))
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
	privateRouter := Router(pool.Ping, nil, privateAccounts)
	call(privateRouter, "POST", "register", credentials(username, password), nil, 403)

	// The second service has a fresh client rate limiter.
	for i := 0; i < 9; i++ {
		call(privateRouter, "POST", "login", credentials(username, "wrong password"), nil, 401)
	}
	call(privateRouter, "POST", "login", credentials(username, "wrong password"), nil, 429)
}
