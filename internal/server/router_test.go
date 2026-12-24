package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestRouter(t *testing.T) {
	frontend := fstest.MapFS{
		"index.html": {Data: []byte("<html>Serpentmaster</html>")},
	}
	router := Router(func(context.Context) error { return errors.New("offline") }, frontend, nil, nil, nil)

	for _, test := range []struct {
		path string
		code int
		body string
	}{
		{"/healthz", http.StatusOK, ""},
		{"/readyz", http.StatusServiceUnavailable, "database unavailable"},
		{"/api/v1/status", http.StatusOK, `"status":"ok"`},
		{"/api/openapi.json", http.StatusOK, `"openapi":"3.1.0"`},
		{"/settings/profile", http.StatusOK, "<html>Serpentmaster</html>"},
		{"/api/v1/unknown", http.StatusNotFound, ""},
		{"/assets/missing.js", http.StatusNotFound, ""},
	} {
		t.Run(test.path, func(t *testing.T) {
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, test.path, nil))
			if response.Code != test.code || !strings.Contains(response.Body.String(), test.body) {
				t.Fatalf("got status %d and body %q, want %d containing %q", response.Code, response.Body, test.code, test.body)
			}
			if test.code == http.StatusNotFound && strings.Contains(response.Body.String(), "<html>") {
				t.Fatal("not-found request returned the frontend")
			}
		})
	}
}

func TestCrossOriginWriteIsRejected(t *testing.T) {
	router := Router(func(context.Context) error { return nil }, nil, nil, nil, nil)
	request := httptest.NewRequest(http.MethodPost, "http://example.com/api/v1/status", nil)
	request.Header.Set("Origin", "https://other.example")
	request.Header.Set("Sec-Fetch-Site", "cross-site")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("got status %d, want %d", response.Code, http.StatusForbidden)
	}
}
