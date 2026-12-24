package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"serpentmaster/internal/auth"
	"serpentmaster/internal/config"
	"serpentmaster/internal/database/generated"
	"serpentmaster/internal/jellyfin"
	"serpentmaster/internal/server"
	"serpentmaster/internal/workspace"
	"serpentmaster/migrations"
)

func main() {
	if err := run(); err != nil {
		slog.Error("command failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	args := os.Args[1:]
	if len(args) == 1 && args[0] == "openapi" {
		api := server.RegisterAPI(chi.NewRouter(), nil, nil, nil)
		return json.NewEncoder(os.Stdout).Encode(api.OpenAPI())
	}
	if len(args) == 1 && args[0] == "healthcheck" {
		port := os.Getenv("APP_PORT")
		if port == "" {
			port = "8080"
		}
		client := http.Client{Timeout: 3 * time.Second}
		response, err := client.Get("http://127.0.0.1:" + port + "/readyz")
		if err != nil {
			return err
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			return fmt.Errorf("readiness check returned %s", response.Status)
		}
		return nil
	}

	migrate := len(args) == 2 && args[0] == "migrate" && args[1] == "up"
	if len(args) != 0 && !migrate {
		return errors.New("usage: serpentmaster [openapi | healthcheck | migrate up]")
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	logger := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: cfg.LogLevel}))

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return errors.New("could not initialize the database pool; check DATABASE_URL")
	}
	defer pool.Close()

	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.Files)
	if err != nil {
		return err
	}
	migrationCtx, cancel := context.WithTimeout(ctx, time.Minute)
	_, err = provider.Up(migrationCtx)
	cancel()
	if err != nil {
		return fmt.Errorf("apply database migrations: %w", err)
	}
	if migrate {
		return nil
	}
	sessions, stopCleanup := auth.NewSessions(pool, logger, cfg.SessionLifetime, cfg.SessionIdleTimeout, cfg.SecureCookies)
	defer stopCleanup()
	queries := generated.New(pool)
	accounts, err := auth.New(queries, sessions, logger, cfg.RegistrationEnabled)
	if err != nil {
		return err
	}

	music, err := jellyfin.New(queries, accounts, cfg.JellyfinServers)
	if err != nil {
		return err
	}

	httpServer := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           server.Router(pool.Ping, frontendFS(), accounts, workspace.New(queries, accounts, logger), music),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	serverErr := make(chan error, 1)
	go func() {
		logger.Info("http server listening", "port", cfg.Port)
		serverErr <- httpServer.ListenAndServe()
	}()

	select {
	case err := <-serverErr:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			httpServer.Close()
			return err
		}
		if err := <-serverErr; !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}
