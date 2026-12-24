package server

import (
	"context"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"serpentmaster/internal/auth"
	"serpentmaster/internal/jellyfin"
	"serpentmaster/internal/workspace"
)

type statusResponse struct {
	Body struct {
		Status string `json:"status"`
	}
}

func RegisterAPI(router chi.Router, accounts *auth.Service, documents *workspace.Service, music *jellyfin.Service) huma.API {
	config := huma.DefaultConfig("Serpentmaster API", "0.1.0")
	config.OpenAPIPath = "/api/openapi"
	config.DocsPath = "/api/docs"
	config.SchemasPath = "/api/schemas"
	config.Transformers = append(config.Transformers, auth.RedactCredentialErrors)
	api := humachi.New(router, config)
	huma.Get(api, "/api/v1/status", func(context.Context, *struct{}) (*statusResponse, error) {
		output := &statusResponse{}
		output.Body.Status = "ok"
		return output, nil
	})
	auth.Register(api, accounts)
	workspace.Register(api, documents)
	jellyfin.Register(api, music)
	return api
}

func Router(ping func(context.Context) error, frontend fs.FS, accounts *auth.Service, documents *workspace.Service, music *jellyfin.Service) http.Handler {
	router := chi.NewRouter()
	router.Use(middleware.RequestID, middleware.Recoverer)
	router.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	router.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := ping(ctx); err != nil {
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	if accounts == nil {
		RegisterAPI(router, nil, documents, music)
	} else {
		router.Group(func(apiRouter chi.Router) {
			apiRouter.Use(accounts.Middleware)
			RegisterAPI(apiRouter, accounts, documents, music)
		})
	}

	if frontend != nil {
		files := http.FileServerFS(frontend)
		router.Get("/*", func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
				http.NotFound(w, r)
				return
			}
			name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
			info, err := fs.Stat(frontend, name)
			if err == nil && !info.IsDir() {
				files.ServeHTTP(w, r)
				return
			}
			if path.Ext(name) != "" || name == "assets" || strings.HasPrefix(name, "assets/") {
				http.NotFound(w, r)
				return
			}
			index, err := fs.ReadFile(frontend, "index.html")
			if err != nil {
				http.Error(w, "frontend unavailable", http.StatusServiceUnavailable)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write(index)
		})
	}
	return http.NewCrossOriginProtection().Handler(router)
}
