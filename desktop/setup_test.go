package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestEditorURL(t *testing.T) {
	for _, input := range []string{
		"",
		"http://example.com",
		"http://localhost.example.com:5173",
		"https://person:password@example.com",
		"https://example.com/other",
		"https://example.com/%2f",
		"https://example.com?query",
		"https://example.com#fragment",
	} {
		if _, err := editorURL(input); err == nil {
			t.Errorf("accepted invalid server origin %q", input)
		}
	}
	for input, want := range map[string]string{
		" https://example.com:8443/ ": "https://example.com:8443/editor",
		"http://localhost:5173":       "http://localhost:5173/editor",
		"http://127.0.0.1:5173":       "http://127.0.0.1:5173/editor",
		"http://[::1]:5173":           "http://[::1]:5173/editor",
	} {
		got, err := editorURL(input)
		if err != nil || got != want {
			t.Errorf("editorURL(%q) = %q, %v; want %q", input, got, err, want)
		}
	}
}

func TestSetupSavesServer(t *testing.T) {
	configFile := filepath.Join(t.TempDir(), "Serpentmaster", "server.txt")
	handler := newSetupHandler(configFile)
	page := httptest.NewRecorder()
	handler.ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/", nil))
	match := regexp.MustCompile(`name="token" value="([^"]+)"`).FindStringSubmatch(page.Body.String())
	if page.Code != http.StatusOK || len(match) != 2 {
		t.Fatalf("setup page status %d, token present: %t", page.Code, len(match) == 2)
	}

	submit := func(token, server string) *httptest.ResponseRecorder {
		t.Helper()
		form := url.Values{"token": {token}, "server": {server}}
		request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}
	if got := submit("", "https://example.com").Code; got != http.StatusForbidden {
		t.Fatalf("missing token returned %d", got)
	}
	if got := submit(match[1], "http://example.com").Code; got != http.StatusBadRequest {
		t.Fatalf("invalid origin returned %d", got)
	}
	if _, err := os.Stat(configFile); !os.IsNotExist(err) {
		t.Fatalf("invalid submissions wrote the config or caused an unexpected error: %v", err)
	}
	response := submit(match[1], "https://example.com/")
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `href="https://example.com/editor"`) {
		t.Fatalf("connect response %d: %s", response.Code, response.Body.String())
	}
	saved, err := os.ReadFile(configFile)
	if err != nil || string(saved) != "https://example.com\n" {
		t.Fatalf("saved origin = %q, %v", saved, err)
	}
}
