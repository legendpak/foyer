// Command portal serves the Portal app. "portal healthcheck" checks a running one.
package main

import (
	"cmp"
	"embed"
	"io/fs"
	"log/slog"
	"os"

	"github.com/legendpak/foyer/backend/internal/server"
	"github.com/legendpak/foyer/backend/internal/spa"
)

// dist holds the build of frontend/portal, copied in before this command is
// compiled. Only its .gitkeep is in git.
//
//go:embed all:dist
var dist embed.FS

func main() {
	build, err := fs.Sub(dist, "dist")
	if err != nil {
		slog.Error(err.Error())
		os.Exit(1)
	}
	handler, err := spa.Handler(build)
	if err != nil {
		slog.Error(err.Error())
		os.Exit(1)
	}
	os.Exit(server.Main(os.Args[1:], cmp.Or(os.Getenv("FOYER_LISTEN"), ":8080"), handler))
}
