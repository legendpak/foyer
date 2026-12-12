package portal

import (
	"bytes"
	"compress/flate"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/legendpak/foyer/backend/internal/auth"
	"github.com/legendpak/foyer/backend/internal/seal"
	"github.com/legendpak/foyer/backend/internal/signin"
)

const (
	sessionCookie = "__Host-foyer_session"

	// refreshAfter is how long the Portal relies on an ID token. Within it, a
	// change at the identity provider reaches the session.
	refreshAfter = 15 * time.Minute

	// sessionLifetime is how long the browser keeps an unused session. It is
	// the identity provider's default lifetime of a refresh token, which each
	// refresh renews.
	sessionLifetime = 30 * 24 * time.Hour

	// maxCookie is the size every browser accepts for a cookie with its name
	// and attributes.
	maxCookie = 4096

	refreshTimeout = 30 * time.Second
)

// session is the content of the session cookie.
type session struct {
	ID      string // random, and the same after a refresh
	Tokens  signin.Tokens
	Checked time.Time // when the identity provider issued the tokens
}

// sessions keeps each Member's session in a sealed cookie. It remembers only
// what a cookie can't say: which refresh tokens were just spent and which
// sessions have ended. Both are lost on a restart. Then a request that carries
// a spent token makes the Member sign in again.
type sessions struct {
	signin    *signin.Client
	sealer    *seal.Sealer
	mapGroups func(claim []string) (serviceGroups, trustTiers []string)
	now       func() time.Time

	mu       sync.Mutex
	renewals map[string]*renewal  // by the refresh token they spend
	ended    map[string]time.Time // by session ID, until no browser keeps the cookie
}

// renewal is one use of a refresh token, shared by every request that carries
// the token.
type renewal struct {
	done chan struct{} // closed once the fields below are set
	session
	err error
}

func newSessions(client *signin.Client, config Config) (*sessions, error) {
	sealer, err := seal.New(config.SessionKeys)
	if err != nil {
		return nil, err
	}
	return &sessions{
		signin:    client,
		sealer:    sealer,
		mapGroups: config.MapGroups,
		now:       config.Now,
		renewals:  map[string]*renewal{},
		ended:     map[string]time.Time{},
	}, nil
}

// start gives the browser a new session.
func (s *sessions) start(w http.ResponseWriter, tokens signin.Tokens) error {
	return s.set(w, session{ID: rand.Text(), Tokens: tokens, Checked: s.now()})
}

// end ends the request's session, if it has one.
func (s *sessions) end(w http.ResponseWriter, r *http.Request) {
	if current, ok := s.read(r); ok {
		s.mu.Lock()
		// A refresh that is still running could set the cookie again later.
		s.ended[current.ID] = s.now().Add(sessionLifetime)
		s.mu.Unlock()
	}
	clearSession(w)
}

// load puts the Member of the request's session in its context, after
// refreshing the session if it is due. A request without a valid session
// passes without a Member.
func (s *sessions) load(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		current, ok := s.read(r)
		if !ok {
			if _, err := r.Cookie(sessionCookie); err == nil {
				clearSession(w)
			}
			next.ServeHTTP(w, r)
			return
		}
		if s.stale(current) {
			renewed, err := s.renew(r.Context(), current)
			if err == nil && s.hasEnded(renewed) {
				err = errors.New("the Member signed out")
			}
			if err == nil {
				err = s.set(w, renewed)
			}
			switch {
			case errors.Is(err, signin.ErrUnavailable), errors.Is(err, context.Canceled):
				// Without its answer the Member may have been removed. The
				// cookie stays, for when it answers again.
				slog.Warn("refresh session", "error", err)
				http.Error(w, "the identity provider is unavailable", http.StatusServiceUnavailable)
				return
			case err != nil:
				slog.Info("session ended", "error", err)
				clearSession(w)
				next.ServeHTTP(w, r)
				return
			}
			current = renewed
		}
		member, err := s.member(current)
		if err != nil {
			slog.Error("read session", "error", err)
			next.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r.WithContext(auth.WithMember(r.Context(), member)))
	})
}

func (s *sessions) member(current session) (auth.Member, error) {
	identity, err := signin.ReadIdentity(current.Tokens.ID)
	if err != nil {
		return auth.Member{}, err
	}
	serviceGroups, trustTiers := s.mapGroups(identity.Groups)
	return auth.Member{
		Sub:           identity.Sub,
		Username:      identity.Username,
		DisplayName:   identity.DisplayName,
		Email:         identity.Email,
		ServiceGroups: serviceGroups,
		TrustTiers:    trustTiers,
		AuthTime:      identity.AuthTime,
	}, nil
}

func (s *sessions) stale(current session) bool {
	return s.now().Sub(current.Checked) > refreshAfter
}

// renew returns the session with new tokens. The identity provider accepts a
// refresh token once, so requests with the same one share the result, even
// those that arrive after it: they were sent before the browser got the new
// cookie, or it never got it.
func (s *sessions) renew(ctx context.Context, current session) (session, error) {
	key := current.Tokens.Refresh
	s.mu.Lock()
	s.forget()
	r, ok := s.renewals[key]
	if !ok {
		r = &renewal{done: make(chan struct{})}
		s.renewals[key] = r
		// Not tied to this request: if it goes away, the token is spent all the same.
		go s.run(context.WithoutCancel(ctx), r, current)
	}
	s.mu.Unlock()

	select {
	case <-r.done:
		return r.session, r.err
	case <-ctx.Done():
		return session{}, ctx.Err()
	}
}

func (s *sessions) run(ctx context.Context, r *renewal, current session) {
	ctx, cancel := context.WithTimeout(ctx, refreshTimeout)
	defer cancel()
	tokens, err := s.signin.Refresh(ctx, current.Tokens)

	s.mu.Lock()
	defer s.mu.Unlock()
	r.session = session{ID: current.ID, Tokens: tokens, Checked: s.now()}
	r.err = err
	if err != nil {
		delete(s.renewals, current.Tokens.Refresh)
	}
	close(r.done)
}

// forget drops what is no longer needed. The caller holds s.mu.
func (s *sessions) forget() {
	for key, r := range s.renewals {
		select {
		case <-r.done:
			if s.stale(r.session) {
				delete(s.renewals, key)
			}
		default:
		}
	}
	for id, until := range s.ended {
		if s.now().After(until) {
			delete(s.ended, id)
		}
	}
}

func (s *sessions) hasEnded(current session) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ended := s.ended[current.ID]
	return ended
}

// read returns the session in the request's cookie, unless it has ended.
func (s *sessions) read(r *http.Request) (session, bool) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return session{}, false
	}
	compressed, err := s.sealer.Open(sessionCookie, cookie.Value)
	if err != nil {
		return session{}, false
	}
	var current session
	if err := json.NewDecoder(flate.NewReader(bytes.NewReader(compressed))).Decode(&current); err != nil {
		return session{}, false
	}
	return current, !s.hasEnded(current)
}

func (s *sessions) set(w http.ResponseWriter, current session) error {
	// Compression undoes the cost of base64 inside the ID token, which is most
	// of the cookie.
	var compressed bytes.Buffer
	writer, err := flate.NewWriter(&compressed, flate.BestCompression)
	if err != nil {
		return err
	}
	if err := errors.Join(json.NewEncoder(writer).Encode(current), writer.Close()); err != nil {
		return err
	}
	cookie := newSessionCookie(s.sealer.Seal(sessionCookie, compressed.Bytes()), int(sessionLifetime.Seconds()))
	// A browser silently ignores a cookie that is too large.
	if size := len(cookie.String()); size > maxCookie {
		return fmt.Errorf("the session cookie is %d bytes and browsers keep %d: the Member has too many or too long claims", size, maxCookie)
	}
	http.SetCookie(w, cookie)
	return nil
}

func clearSession(w http.ResponseWriter) {
	http.SetCookie(w, newSessionCookie("", -1))
}

func newSessionCookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     sessionCookie,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	}
}
