package passwordpolicy_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/legendpak/foyer/backend/internal/fakes"
	"github.com/legendpak/foyer/backend/internal/passwordpolicy"
)

const (
	strong = "correct horse battery staple"
	// The SHA-1 of strong, from sha1sum.
	strongHash = "ABF7AAD6438836DBE526AA231ABDE2D0EEF74D42"
)

// newChecker returns a checker of fake, and what it logs.
func newChecker(fake *fakes.BreachedPasswords) (*passwordpolicy.Checker, *bytes.Buffer) {
	log := new(bytes.Buffer)
	return passwordpolicy.NewChecker(fake.URL, slog.New(slog.NewTextHandler(log, nil))), log
}

func TestCheckRejectsBreachedPassword(t *testing.T) {
	t.Parallel()
	fake := fakes.NewBreachedPasswords(t, map[string]int{strong: 1})
	checker, log := newChecker(fake)
	if got := checker.Check(t.Context(), strong, contextWords); got != passwordpolicy.Breached {
		t.Errorf("got %q, want %q", got, passwordpolicy.Breached)
	}
	if log.Len() > 0 {
		t.Errorf("logged %s", log)
	}
}

func TestCheckAcceptsPasswordWithoutABreach(t *testing.T) {
	t.Parallel()
	for name, counts := range map[string]map[string]int{
		"not listed":  {"another password": 5},
		"padding row": {strong: 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			checker, log := newChecker(fakes.NewBreachedPasswords(t, counts))
			if got := checker.Check(t.Context(), strong, contextWords); got != passwordpolicy.Accepted {
				t.Errorf("got %q, want accepted", got)
			}
			if log.Len() > 0 {
				t.Errorf("logged %s", log)
			}
		})
	}
}

func TestOnlyAHashPrefixIsSent(t *testing.T) {
	t.Parallel()
	fake := fakes.NewBreachedPasswords(t, nil)
	checker, _ := newChecker(fake)
	checker.Check(t.Context(), strong, contextWords)

	requests := fake.Requests()
	if len(requests) != 1 {
		t.Fatalf("got %d requests, want 1", len(requests))
	}
	got := requests[0]
	if got.Method != http.MethodGet || got.Path != "/range/"+strongHash[:5] || len(got.Query) > 0 || len(got.Body) > 0 {
		t.Errorf("sent %s %s, query %v, body %q", got.Method, got.Path, got.Query, got.Body)
	}
	if got.Header.Get("Add-Padding") != "true" {
		t.Error("didn't ask for padding")
	}
	for name, values := range got.Header {
		if value := strings.ToUpper(strings.Join(values, " ")); strings.Contains(value, strongHash[5:]) || strings.Contains(value, strings.ToUpper(strong)) {
			t.Errorf("the %s header gives the password away", name)
		}
	}
}

func TestPasswordRejectedLocallyIsNotLookedUp(t *testing.T) {
	t.Parallel()
	fake := fakes.NewBreachedPasswords(t, nil)
	checker, log := newChecker(fake)
	for password, want := range map[string]passwordpolicy.Reason{
		"password":          passwordpolicy.TooShort,
		"password1234567":   passwordpolicy.Guessable,
		"alice-mediaserver": passwordpolicy.ContextWord,
	} {
		if got := checker.Check(t.Context(), password, contextWords); got != want {
			t.Errorf("%q: got %q, want %q", password, got, want)
		}
	}
	if n := len(fake.Requests()); n > 0 {
		t.Errorf("sent %d requests", n)
	}
	if log.Len() > 0 {
		t.Errorf("logged %s", log)
	}
}

func TestCheckFailsOpen(t *testing.T) {
	t.Parallel()
	respond := func(status int, body string) func(*fakes.BreachedPasswords) {
		return func(fake *fakes.BreachedPasswords) {
			fake.RespondWith(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(status)
				_, _ = w.Write([]byte(body))
			})
		}
	}
	row := strongHash[5:] + ":3"
	failures := map[string]func(*fakes.BreachedPasswords){
		"unreachable":    (*fakes.BreachedPasswords).Stop,
		"error status":   respond(http.StatusServiceUnavailable, row),
		"not a range":    respond(http.StatusOK, "<!doctype html>"),
		"empty answer":   respond(http.StatusOK, ""),
		"endless answer": respond(http.StatusOK, strings.Repeat("0018A45C4D1DEF81644B54AB7F969B88D65:13\r\n", 100_000)),
		"redirect": func(fake *fakes.BreachedPasswords) {
			fake.RespondWith(func(w http.ResponseWriter, req *http.Request) {
				http.Redirect(w, req, "/elsewhere", http.StatusFound)
			})
		},
		"malformed redirect that repeats the path": func(fake *fakes.BreachedPasswords) {
			fake.RespondWith(func(w http.ResponseWriter, req *http.Request) {
				w.Header().Set("Location", "http://[bad"+req.URL.Path)
				w.WriteHeader(http.StatusFound)
			})
		},
		"no answer": func(fake *fakes.BreachedPasswords) {
			fake.RespondWith(func(_ http.ResponseWriter, req *http.Request) { <-req.Context().Done() })
		},
	}
	for name, fail := range failures {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			fake := fakes.NewBreachedPasswords(t, map[string]int{strong: 3})
			fail(fake)
			checker, log := newChecker(fake)
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			if got := checker.Check(ctx, strong, contextWords); got != passwordpolicy.Accepted {
				t.Errorf("got %q, want accepted", got)
			}
			if ctx.Err() != nil {
				t.Error("the checker has no timeout of its own")
			}
			if !strings.Contains(log.String(), "breached-password check skipped") {
				t.Errorf("didn't log the skipped check: %q", log)
			}
			for _, secret := range []string{strong, strongHash[:5], strongHash[5:]} {
				if strings.Contains(log.String(), secret) {
					t.Errorf("logged %q: %s", secret, log)
				}
			}
			if n := len(fake.Requests()); n > 1 {
				t.Errorf("sent %d requests", n)
			}
		})
	}
}
