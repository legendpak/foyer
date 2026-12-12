package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/legendpak/foyer/backend/internal/config/configtest"
)

var files = fstest.MapFS{"dist/200.html": {Data: []byte("<h1>app</h1>")}}

func TestStartServesTheExampleWithoutContactingAnything(t *testing.T) {
	t.Parallel()
	// Every other system is at this address. It records connections, so it
	// also sees a client that gives up before sending a request.
	contacted := make(chan net.Conn, 100)
	other := httptest.NewUnstartedServer(http.NotFoundHandler())
	other.Config.ConnState = func(conn net.Conn, state http.ConnState) {
		if state == http.StateNew {
			contacted <- conn
		}
	}
	other.Start()
	t.Cleanup(other.Close)

	env := configtest.Example(t, "portal")
	env["FOYER_OIDC_ISSUER"] = other.URL
	env["FOYER_ADMIN_URL"] = other.URL
	listen, handler, err := start(configtest.Environ(env), files)
	if err != nil {
		t.Fatal(err)
	}
	if listen != ":8080" {
		t.Errorf("listen = %q", listen)
	}
	page := httptest.NewRecorder()
	handler.ServeHTTP(page, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
	if page.Code != http.StatusOK || page.Body.String() != "<h1>app</h1>" {
		t.Errorf("GET / = %d %q", page.Code, page.Body)
	}
	if n := len(contacted); n != 0 {
		t.Errorf("starting made %d connections to other systems", n)
	}
}

func TestStartRefusesAWrongConfiguration(t *testing.T) {
	t.Parallel()
	env := configtest.Example(t, "portal")
	delete(env, "FOYER_ORIGIN")
	if _, _, err := start(configtest.Environ(env), files); err == nil || !strings.Contains(err.Error(), "FOYER_ORIGIN: ") {
		t.Errorf("error = %v, want one about FOYER_ORIGIN", err)
	}
}
