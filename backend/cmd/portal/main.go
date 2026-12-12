// Command portal serves the Portal app. "portal healthcheck" checks a running one.
package main

import (
	"embed"
	"io/fs"
	"net/http"
	"os"

	"github.com/legendpak/foyer/backend/internal/config"
	"github.com/legendpak/foyer/backend/internal/server"
	"github.com/legendpak/foyer/backend/internal/spa"
)

// dist holds the build of frontend/portal, copied in before this command is
// compiled. Only its .gitkeep is in git.
//
//go:embed all:dist
var dist embed.FS

func main() {
	os.Exit(server.Main(os.Args[1:], server.App{
		Listen: func() (string, error) { return config.PortalListen(os.Environ()) },
		Start:  func() (string, http.Handler, error) { return start(os.Environ(), dist) },
	}))
}

// start reads the configuration and builds the handler for the SPA in
// files' dist directory.
func start(environ []string, files fs.FS) (listen string, handler http.Handler, err error) {
	cfg, err := config.LoadPortal(environ)
	if err != nil {
		return "", nil, err
	}
	build, err := fs.Sub(files, "dist")
	if err != nil {
		return "", nil, err
	}
	handler, err = spa.Handler(build)
	return cfg.Listen, handler, err
}
