// Package spa serves a SvelteKit static single-page app.
package spa

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

// Fallback is the page adapter-static writes for the routes the client router
// resolves.
const Fallback = "200.html"

// Handler serves the files in build, and the Fallback page for every path that
// has no file. It returns an error if build holds no Fallback page, so a binary
// compiled without its frontend fails at startup instead of serving nothing.
// Methods other than GET and HEAD get a 405, so that a call to a route the app
// doesn't have can't pass for a success.
func Handler(build fs.FS) (http.Handler, error) {
	page, err := fs.ReadFile(build, Fallback)
	if err != nil {
		return nil, fmt.Errorf("the SPA build is missing, build the frontend before the binary: %w", err)
	}
	files := http.FileServerFS(build)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		info, err := fs.Stat(build, name)
		isFile := err == nil && !info.IsDir()
		switch {
		case isFile && strings.HasPrefix(name, "_app/immutable/"):
			// SvelteKit puts a content hash in these file names.
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			files.ServeHTTP(w, r)
		case isFile:
			w.Header().Set("Cache-Control", "no-cache")
			files.ServeHTTP(w, r)
		case err != nil && !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, fs.ErrInvalid):
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		case strings.HasPrefix(name, "_app/"):
			// A missing asset, such as one from an older build, must not be answered with HTML.
			http.NotFound(w, r)
		default:
			w.Header().Set("Cache-Control", "no-cache")
			// Not ServeFileFS, which redirects paths that end in /index.html.
			http.ServeContent(w, r, Fallback, time.Time{}, bytes.NewReader(page))
		}
	}), nil
}
