// Package fakes holds in-process stand-ins for the external systems Foyer
// talks to. Each one records the requests it gets, so a test can check what
// was sent and what never was.
package fakes

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"sync"
	"testing"
)

// Request is one request that a fake got.
type Request struct {
	Method string
	Path   string
	Query  url.Values
	Header http.Header
	Body   []byte
}

// recorder is an HTTP server that records every request before it answers.
type recorder struct {
	// URL is the fake's base URL, without a trailing slash.
	URL string

	mu       sync.Mutex
	requests []Request
	override http.HandlerFunc
	server   *httptest.Server
}

// start serves handler until the test ends.
func (r *recorder) start(t testing.TB, handler http.Handler) {
	t.Helper()
	r.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, err := io.ReadAll(req.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		req.Body = io.NopCloser(bytes.NewReader(body))
		r.mu.Lock()
		r.requests = append(r.requests, Request{
			Method: req.Method,
			Path:   req.URL.Path,
			Query:  req.URL.Query(),
			Header: req.Header.Clone(),
			Body:   body,
		})
		override := r.override
		r.mu.Unlock()
		if override != nil {
			override(w, req)
			return
		}
		handler.ServeHTTP(w, req)
	}))
	r.URL = r.server.URL
	t.Cleanup(r.server.Close)
}

// Requests returns every request so far, oldest first.
func (r *recorder) Requests() []Request {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.requests)
}

// RespondWith makes the fake answer every later request with handler instead,
// for example with an error. Requests are still recorded.
func (r *recorder) RespondWith(handler http.HandlerFunc) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.override = handler
}

// Stop makes the fake unreachable.
func (r *recorder) Stop() {
	r.server.Close()
}
