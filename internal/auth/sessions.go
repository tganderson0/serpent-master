package auth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"log/slog"
	"net/http"
	"time"

	"github.com/alexedwards/scs/pgxstore"
	"github.com/alexedwards/scs/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

type requestTokenKey struct{}

type sessionStore struct {
	*pgxstore.PostgresStore
	pool *pgxpool.Pool
}

func (s sessionStore) CommitCtx(ctx context.Context, token string, data []byte, expiry time.Time) error {
	if token == ctx.Value(requestTokenKey{}) {
		// Refresh only an existing session so an in-flight request cannot undo logout or token renewal.
		_, err := s.pool.Exec(ctx, `UPDATE sessions SET data = $2, expiry = GREATEST(expiry, $3)
			WHERE token = $1 AND expiry > CURRENT_TIMESTAMP`, token, data, expiry)
		return err
	}
	return s.PostgresStore.CommitCtx(ctx, token, data, expiry)
}

func NewSessions(pool *pgxpool.Pool, logger *slog.Logger, lifetime, idle time.Duration, secure bool) (*scs.SessionManager, func()) {
	store := pgxstore.New(pool)
	sessions := scs.New()
	sessions.Store = sessionStore{PostgresStore: store, pool: pool}
	sessions.HashTokenInStore = true
	sessions.Lifetime = lifetime
	sessions.IdleTimeout = idle
	sessions.Cookie.Name = "serpentmaster_session"
	sessions.Cookie.Path = "/"
	sessions.Cookie.HttpOnly = true
	sessions.Cookie.Secure = secure
	sessions.Cookie.SameSite = http.SameSiteLaxMode
	sessions.Cookie.Persist = true
	if secure {
		sessions.Cookie.Name = "__Host-serpentmaster_session"
	}
	sessions.ErrorFunc = func(w http.ResponseWriter, r *http.Request, err error) {
		logger.ErrorContext(r.Context(), "session storage failure", "error", err)
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"title":"Internal Server Error","status":500,"detail":"Authentication service unavailable."}`))
	}
	return sessions, store.StopCleanup
}

func (s *Service) Middleware(next http.Handler) http.Handler {
	loaded := s.sessions.LoadAndSave(next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if cookie, err := r.Cookie(s.sessions.Cookie.Name); err == nil {
			hash := sha256.Sum256([]byte(cookie.Value))
			storedToken := base64.RawURLEncoding.EncodeToString(hash[:])
			r = r.WithContext(context.WithValue(r.Context(), requestTokenKey{}, storedToken))
		}
		loaded.ServeHTTP(w, r)
	})
}
