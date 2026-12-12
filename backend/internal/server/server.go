// Package server runs an app's HTTP listener and checks it from outside the
// process.
package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"syscall"
	"time"
)

const (
	healthPath        = "/healthz"
	healthBody        = "ok"
	healthTimeout     = 3 * time.Second
	readHeaderTimeout = 10 * time.Second
	idleTimeout       = 2 * time.Minute
	shutdownTimeout   = 10 * time.Second
)

// App is what Main runs.
type App struct {
	// Listen returns the address the app listens on. It reads nothing else, so
	// healthcheck works without the app's secret files.
	Listen func() (string, error)
	// Start reads the whole configuration and returns the address to listen on
	// and the handler to serve there.
	Start func() (listen string, handler http.Handler, err error)
}

// Main is the command line both apps share. With no arguments it starts app and
// serves until SIGINT or SIGTERM. "healthcheck" checks the server already
// running on app's address. It returns the process exit code.
func Main(args []string, app App) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var err error
	switch {
	case len(args) == 0:
		err = start(ctx, app)
	case len(args) == 1 && args[0] == "healthcheck":
		err = healthcheck(ctx, app)
	default:
		fmt.Fprintf(os.Stderr, "unknown arguments %q; run with none to serve, or with \"healthcheck\"\n", args)
		return 2
	}
	if err != nil {
		slog.Error(err.Error())
		return 1
	}
	return 0
}

func start(ctx context.Context, app App) error {
	listen, handler, err := app.Start()
	if err != nil {
		return fmt.Errorf("refusing to start:\n%w", err)
	}
	listener, err := new(net.ListenConfig).Listen(ctx, "tcp", listen)
	if err != nil {
		return err
	}
	slog.Info("listening", "address", listener.Addr().String())
	return Serve(ctx, listener, handler)
}

func healthcheck(ctx context.Context, app App) error {
	listen, err := app.Listen()
	if err != nil {
		return err
	}
	return Healthcheck(ctx, listen)
}

// Serve answers /healthz and passes every other request to handler. When ctx
// ends it stops accepting connections and lets open requests finish.
func Serve(ctx context.Context, listener net.Listener, handler http.Handler) error {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+healthPath, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = io.WriteString(w, healthBody)
	})
	mux.Handle("/", handler)

	server := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: readHeaderTimeout,
		IdleTimeout:       idleTimeout,
	}
	failed := make(chan error, 1)
	go func() { failed <- server.Serve(listener) }()

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdown); err != nil {
		return fmt.Errorf("shut down: %w", err)
	}
	return nil
}

// Healthcheck calls /healthz on the server that listens on listen and returns
// an error unless it answers ok.
func Healthcheck(ctx context.Context, listen string) error {
	address, err := dialAddress(listen)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, healthTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+address+healthPath, nil)
	if err != nil {
		return err
	}
	// Its own transport, so that proxy settings in the environment don't apply.
	client := &http.Client{Transport: &http.Transport{}}
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("healthcheck: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(res.Body, int64(len(healthBody))+1))
	if err != nil {
		return fmt.Errorf("healthcheck: %w", err)
	}
	if res.StatusCode != http.StatusOK || string(body) != healthBody {
		return errors.New("healthcheck: unexpected answer, status " + res.Status)
	}
	return nil
}

// dialAddress turns a listen address into one to connect to: a server on every
// interface is reached over loopback.
func dialAddress(listen string) (string, error) {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return "", fmt.Errorf("listen address: %w", err)
	}
	if host == "" {
		host = "127.0.0.1"
	}
	if ip, err := netip.ParseAddr(host); err == nil && ip.IsUnspecified() {
		host = "127.0.0.1"
		if ip.Is6() {
			host = "::1"
		}
	}
	return net.JoinHostPort(host, port), nil
}
