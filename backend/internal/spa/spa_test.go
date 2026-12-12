package spa_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/legendpak/foyer/backend/internal/spa"
)

func TestHandler(t *testing.T) {
	t.Parallel()
	handler, err := spa.Handler(fstest.MapFS{
		"200.html":                  {Data: []byte("<h1>app</h1>")},
		"robots.txt":                {Data: []byte("robots")},
		"_app/immutable/start.1.js": {Data: []byte("start()")},
	})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	const immutable = "public, max-age=31536000, immutable"
	tests := []struct {
		name, path  string
		status      int
		contentType string
		cache       string
		body        string
	}{
		{"root", "/", http.StatusOK, "text/html", "no-cache", "<h1>app</h1>"},
		{"client route", "/some/route", http.StatusOK, "text/html", "no-cache", "<h1>app</h1>"},
		{"client route named index.html", "/some/index.html", http.StatusOK, "text/html", "no-cache", "<h1>app</h1>"},
		{"directory", "/_app", http.StatusOK, "text/html", "no-cache", "<h1>app</h1>"},
		{"file", "/robots.txt", http.StatusOK, "text/plain", "no-cache", "robots"},
		{"hashed asset", "/_app/immutable/start.1.js", http.StatusOK, "text/javascript", immutable, "start()"},
		{"missing asset", "/_app/immutable/start.0.js", http.StatusNotFound, "text/plain", "", "404 page not found\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+tt.path, nil)
			if err != nil {
				t.Fatal(err)
			}
			res, err := server.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = res.Body.Close() }()
			body, err := io.ReadAll(res.Body)
			if err != nil {
				t.Fatal(err)
			}
			if res.StatusCode != tt.status {
				t.Errorf("status = %d, want %d", res.StatusCode, tt.status)
			}
			if got := res.Header.Get("Content-Type"); !strings.HasPrefix(got, tt.contentType) {
				t.Errorf("Content-Type = %q, want %q", got, tt.contentType)
			}
			if got := res.Header.Get("Cache-Control"); got != tt.cache {
				t.Errorf("Cache-Control = %q, want %q", got, tt.cache)
			}
			if string(body) != tt.body {
				t.Errorf("body = %q, want %q", body, tt.body)
			}
		})
	}
}

func TestHandlerRefusesOtherMethods(t *testing.T) {
	t.Parallel()
	handler, err := spa.Handler(fstest.MapFS{"200.html": {Data: []byte("<h1>app</h1>")}})
	if err != nil {
		t.Fatal(err)
	}
	for method, status := range map[string]int{
		http.MethodHead:   http.StatusOK,
		http.MethodPost:   http.StatusMethodNotAllowed,
		http.MethodDelete: http.StatusMethodNotAllowed,
	} {
		t.Run(method, func(t *testing.T) {
			t.Parallel()
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, httptest.NewRequestWithContext(t.Context(), method, "/some/route", nil))
			if res.Code != status {
				t.Errorf("status = %d, want %d", res.Code, status)
			}
		})
	}
}

func TestHandlerRefusesMissingBuild(t *testing.T) {
	t.Parallel()
	if _, err := spa.Handler(fstest.MapFS{".gitkeep": {}}); err == nil {
		t.Fatal("Handler accepted a build without a fallback page")
	}
}
