package mediaserver_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/legendpak/foyer/backend/internal/admin/mediaserver"
	"github.com/legendpak/foyer/backend/internal/fakes"
)

const (
	aliceID  = "0a1b2c3d4e5f60718293a4b5c6d7e8f9"
	bobID    = "1b2c3d4e5f60718293a4b5c6d7e8f90a"
	password = `correct "horse" <battery> & staple\ é é `
)

func newClient(fake *fakes.MediaServer) *mediaserver.Client {
	return mediaserver.NewClient(fake.URL, fakes.MediaServerAPIKey)
}

func TestFindAccount(t *testing.T) {
	t.Parallel()
	signedIn := time.Date(2026, 3, 4, 5, 6, 7, 123456700, time.UTC)
	fake := fakes.NewMediaServer(t,
		fakes.MediaUser{ID: aliceID, Name: "alice"},
		fakes.MediaUser{ID: bobID, Name: "bob", LastLoginDate: &signedIn},
	)

	alice, err := newClient(fake).FindAccount(t.Context(), "alice")
	if err != nil {
		t.Fatal(err)
	}
	if last := alice.LastLogin(); last != nil {
		t.Errorf("alice never signed in, got %v", last)
	}
	bob, err := newClient(fake).FindAccount(t.Context(), "bob")
	if err != nil {
		t.Fatal(err)
	}
	if last := bob.LastLogin(); last == nil || !last.Equal(signedIn) {
		t.Errorf("bob last signed in at %v, got %v", signedIn, last)
	}
}

func TestFindAccountRefuses(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		username string
		names    []string
	}{
		"no match":                     {"alice", []string{"bob", "alice2", " alice"}},
		"no users":                     {"alice", nil},
		"several matches":              {"alice", []string{"alice", "alice"}},
		"differs only in case":         {"alice", []string{"Alice"}},
		"another differs only in case": {"alice", []string{"alice", "ALICE"}},
		"empty username":               {"", []string{""}},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var users []fakes.MediaUser
			for i, name := range test.names {
				users = append(users, fakes.MediaUser{ID: aliceID[i:] + aliceID[:i], Name: name})
			}
			fake := fakes.NewMediaServer(t, users...)
			client := newClient(fake)
			account, err := client.FindAccount(t.Context(), test.username)
			if !errors.Is(err, mediaserver.ErrAccountNotFound) {
				t.Errorf("got %v, want ErrAccountNotFound", err)
			}
			// Even a caller that ignores the error can't set a password.
			if err := client.SetPassword(t.Context(), account, password); err == nil {
				t.Error("set a password without an account")
			}
			wantNoPasswordRequest(t, fake)
		})
	}
}

func TestFindAccountFailsOnUnexpectedAnswer(t *testing.T) {
	t.Parallel()
	answers := map[string]http.HandlerFunc{
		"error status": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) },
		"not JSON":     func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<!doctype html>")) },
		"cut off":      func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`[{"Id":"1","Name":"alice"}`)) },
		"no id":        func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`[{"Name":"alice"}]`)) },
		"unreadable date": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`[{"Id":"1","Name":"alice","LastLoginDate":"yesterday"}]`))
		},
	}
	for name, answer := range answers {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			fake := fakes.NewMediaServer(t)
			fake.RespondWith(answer)
			_, err := newClient(fake).FindAccount(t.Context(), "alice")
			if err != nil && strings.Contains(err.Error(), "yesterday") {
				t.Errorf("the error repeats the answer: %v", err)
			}
			if err == nil || errors.Is(err, mediaserver.ErrAccountNotFound) {
				t.Errorf("got %v, want another error than ErrAccountNotFound", err)
			}
		})
	}
}

func TestSetPassword(t *testing.T) {
	t.Parallel()
	fake := fakes.NewMediaServer(t,
		fakes.MediaUser{ID: aliceID, Name: "alice", Password: "first password"},
		fakes.MediaUser{ID: bobID, Name: "bob", Password: "bob's password"},
	)
	client := newClient(fake)
	account, err := client.FindAccount(t.Context(), "alice")
	if err != nil {
		t.Fatal(err)
	}
	if err := client.SetPassword(t.Context(), account, password); err != nil {
		t.Fatal(err)
	}
	if got := fake.Password(aliceID); got != password {
		t.Errorf("alice's password is %q, want it exactly as typed: %q", got, password)
	}
	if got := fake.Password(bobID); got != "bob's password" {
		t.Errorf("bob's password changed to %q", got)
	}

	requests := fake.Requests()
	last := requests[len(requests)-1]
	if got := last.Query.Encode(); last.Path != "/Users/Password" || got != "userId="+aliceID {
		t.Errorf("sent %s?%s", last.Path, got)
	}
	var body map[string]any
	if err := json.Unmarshal(last.Body, &body); err != nil {
		t.Fatal(err)
	}
	if len(body) != 1 || body["NewPw"] != password {
		t.Errorf("sent the fields %v, want only NewPw", body)
	}
}

func TestSetPasswordNeverSendsAnUnusablePassword(t *testing.T) {
	t.Parallel()
	for name, unusable := range map[string]string{
		"empty": "",
		// JSON would replace the byte, so the Member couldn't sign in.
		"invalid UTF-8": "correct horse \xff battery",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			fake := fakes.NewMediaServer(t, fakes.MediaUser{ID: aliceID, Name: "alice", Password: "first password"})
			client := newClient(fake)
			account, err := client.FindAccount(t.Context(), "alice")
			if err != nil {
				t.Fatal(err)
			}
			if err := client.SetPassword(t.Context(), account, unusable); err == nil {
				t.Error("no error")
			}
			wantNoPasswordRequest(t, fake)
		})
	}
}

func TestSetPasswordFailure(t *testing.T) {
	t.Parallel()
	elsewhere := fakes.NewMediaServer(t)
	failures := map[string]func(*fakes.MediaServer){
		"unreachable": (*fakes.MediaServer).Stop,
		"refused, with the password in the answer": func(fake *fakes.MediaServer) {
			fake.RespondWith(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, password, http.StatusForbidden) })
		},
		"malformed redirect that repeats the request": func(fake *fakes.MediaServer) {
			fake.RespondWith(func(w http.ResponseWriter, req *http.Request) {
				w.Header().Set("Location", "http://[bad/"+req.Header.Get("Authorization")+password)
				w.WriteHeader(http.StatusTemporaryRedirect)
			})
		},
		"malformed answer that repeats the request": func(fake *fakes.MediaServer) {
			fake.RespondWith(func(w http.ResponseWriter, req *http.Request) {
				conn, _, err := w.(http.Hijacker).Hijack()
				if err != nil {
					return
				}
				defer func() { _ = conn.Close() }()
				_, _ = conn.Write([]byte("HTTP/1.1 204 No Content\r\n" + req.Header.Get("Authorization") + password + "\r\n\r\n"))
			})
		},
		// Such as a login page in front of the media server.
		"unexpected success": func(fake *fakes.MediaServer) {
			fake.RespondWith(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<!doctype html>")) })
		},
		"redirect that keeps the body": func(fake *fakes.MediaServer) {
			fake.RespondWith(func(w http.ResponseWriter, req *http.Request) {
				http.Redirect(w, req, elsewhere.URL, http.StatusTemporaryRedirect)
			})
		},
	}
	for name, fail := range failures {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			fake := fakes.NewMediaServer(t, fakes.MediaUser{ID: aliceID, Name: "alice"})
			client := newClient(fake)
			account, err := client.FindAccount(t.Context(), "alice")
			if err != nil {
				t.Fatal(err)
			}
			fail(fake)
			err = client.SetPassword(t.Context(), account, password)
			if err == nil {
				t.Fatal("no error")
			}
			for _, secret := range []string{password, "battery", fakes.MediaServerAPIKey} {
				if strings.Contains(err.Error(), secret) {
					t.Errorf("the error holds a secret: %v", err)
				}
			}
			if len(elsewhere.Requests()) > 0 {
				t.Error("followed a redirect with the password")
			}
		})
	}
}

func wantNoPasswordRequest(t *testing.T, fake *fakes.MediaServer) {
	t.Helper()
	for _, request := range fake.Requests() {
		if request.Method != http.MethodGet {
			t.Errorf("sent %s %s", request.Method, request.Path)
		}
	}
}
