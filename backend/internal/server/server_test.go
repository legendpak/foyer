package server_test

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/legendpak/foyer/backend/internal/server"
)

func listen(t *testing.T, address string) net.Listener {
	t.Helper()
	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	return listener
}

func TestHealthcheckAgainstRunningServer(t *testing.T) {
	t.Parallel()
	for _, host := range []string{"", "0.0.0.0", "127.0.0.1"} {
		t.Run("host "+host, func(t *testing.T) {
			t.Parallel()
			listener := listen(t, net.JoinHostPort(host, "0"))
			_, port, err := net.SplitHostPort(listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			address := net.JoinHostPort(host, port)

			ctx, stop := context.WithCancel(t.Context())
			defer stop()
			done := make(chan error, 1)
			go func() { done <- server.Serve(ctx, listener, http.NotFoundHandler()) }()

			if err := server.Healthcheck(t.Context(), address); err != nil {
				t.Errorf("healthcheck of a running server: %v", err)
			}
			stop()
			if err := <-done; err != nil {
				t.Errorf("shut down: %v", err)
			}
			if err := server.Healthcheck(t.Context(), address); err == nil {
				t.Error("healthcheck passed after the server stopped")
			}
		})
	}
}

func TestHealthcheckRefusesOtherAnswers(t *testing.T) {
	t.Parallel()
	answers := map[string]http.HandlerFunc{
		"error status": func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("ok"))
		},
		"other body": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("<!doctype html>"))
		},
	}
	for name, answer := range answers {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			other := httptest.NewServer(answer)
			t.Cleanup(other.Close)
			if err := server.Healthcheck(t.Context(), other.Listener.Addr().String()); err == nil {
				t.Error("healthcheck passed")
			}
		})
	}
}

func TestHealthcheckRefusesBadAddress(t *testing.T) {
	t.Parallel()
	if err := server.Healthcheck(t.Context(), "8080"); err == nil {
		t.Error("healthcheck passed for an address without a port")
	}
}
