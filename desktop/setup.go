package main

import (
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"errors"
	"html/template"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

//go:embed setup.html
var setupHTML string

var setupPage = template.Must(template.New("setup").Parse(setupHTML))

func editorURL(input string) (string, error) {
	server, err := url.Parse(strings.TrimSpace(input))
	if err != nil || !supportedServerScheme(server) || server.Hostname() == "" ||
		server.User != nil || server.RawQuery != "" || server.ForceQuery ||
		server.Fragment != "" || (server.EscapedPath() != "" && server.EscapedPath() != "/") {
		return "", errors.New("enter an HTTPS server origin or a local HTTP origin such as http://localhost:5173")
	}
	server.Path = "/editor"
	return server.String(), nil
}

func supportedServerScheme(server *url.URL) bool {
	if server.Scheme == "https" {
		return true
	}
	host := server.Hostname()
	ip, err := netip.ParseAddr(host)
	return server.Scheme == "http" &&
		(strings.EqualFold(host, "localhost") || (err == nil && ip.Unmap().IsLoopback()))
}

func serveSetup(configFile string) (*http.Server, string, error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, "", err
	}
	address := listener.Addr().String()
	setup := http.NewCrossOriginProtection().Handler(newSetupHandler(configFile))
	server := &http.Server{
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Host != address {
				http.Error(w, "Invalid setup host", http.StatusForbidden)
				return
			}
			setup.ServeHTTP(w, r)
		}),
	}
	go func() { _ = server.Serve(listener) }()
	return server, "http://" + address + "/", nil
}

func newSetupHandler(configFile string) http.Handler {
	token := rand.Text()
	mux := http.NewServeMux()
	render := func(w http.ResponseWriter, status int, message, editor string) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
		w.WriteHeader(status)
		_ = setupPage.Execute(w, struct{ Token, Error, Editor string }{token, message, editor})
	}
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		render(w, http.StatusOK, "", "")
	})
	mux.HandleFunc("POST /{$}", func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if r.ParseForm() != nil || subtle.ConstantTimeCompare([]byte(r.PostForm.Get("token")), []byte(token)) != 1 {
			http.Error(w, "Invalid setup request", http.StatusForbidden)
			return
		}
		editor, err := editorURL(r.PostForm.Get("server"))
		if err != nil {
			render(w, http.StatusBadRequest, err.Error(), "")
			return
		}
		if err := saveOrigin(configFile, strings.TrimSuffix(editor, "/editor")); err != nil {
			render(w, http.StatusInternalServerError, "Could not save your server address.", "")
			return
		}
		render(w, http.StatusOK, "", editor)
	})
	return mux
}

func saveOrigin(path, origin string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".server-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.WriteString(origin + "\n")
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}
