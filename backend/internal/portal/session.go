package portal

import (
	"bytes"
	"compress/flate"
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

	// sessionLifetime is how long the browser keeps an unused session. It is
	// the identity provider's default lifetime of a refresh token, which each
	// refresh renews.
	sessionLifetime = 30 * 24 * time.Hour
)

// session is the content of the session cookie.
type session struct {
	ID     string // random, and the same after a refresh
	Tokens signin.Tokens
}

// sessions keeps each Member's session in a sealed cookie. It remembers only
// which sessions were signed out or replaced by a new sign-in, so that neither
// a refresh that was running nor a copy of the cookie brings one back. A
// restart forgets them. Then a copy works until its refresh token is spent or
// expires.
type sessions struct {
	signin    *signin.Client
	sealer    *seal.Sealer
	mapGroups func(claim []string) (serviceGroups, trustTiers []string)
	now       func() time.Time

	mu    sync.Mutex
	ended map[string]time.Time // by session ID, until no browser keeps the cookie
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
		ended:     map[string]time.Time{},
	}, nil
}

// start gives the browser a new session in place of the one it has.
func (s *sessions) start(w http.ResponseWriter, r *http.Request, tokens signin.Tokens) error {
	s.markEnded(r)
	return s.set(w, session{ID: rand.Text(), Tokens: tokens})
}

// end signs the request's session out, if it has one.
func (s *sessions) end(w http.ResponseWriter, r *http.Request) {
	s.markEnded(r)
	seal.ClearCookie(w, sessionCookie)
}

// markEnded makes every copy of the request's session cookie worthless.
func (s *sessions) markEnded(r *http.Request) {
	current, err := s.read(r)
	if err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, until := range s.ended {
		if s.now().After(until) {
			delete(s.ended, id)
		}
	}
	s.ended[current.ID] = s.now().Add(sessionLifetime)
}

// load puts the Member of the request's session in its context, after
// refreshing the session if it is due. A request without a valid session
// passes without a Member.
func (s *sessions) load(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		member, err := s.member(w, r)
		switch {
		case err == nil:
			r = r.WithContext(auth.WithMember(r.Context(), member))
		case errors.Is(err, signin.ErrUnavailable), r.Context().Err() != nil:
			// Without its answer the Member may have been removed. The cookie
			// stays, for when it answers again.
			slog.Warn("refresh session", "error", err)
			http.Error(w, "the identity provider is unavailable", http.StatusServiceUnavailable)
			return
		case errors.Is(err, http.ErrNoCookie):
		case errors.Is(err, errEnded):
			// The request may be older than the browser's cookie, which may
			// hold a new session by now. So it stays.
		case errors.Is(err, seal.ErrTooLarge):
			slog.Error("refresh session", "error", err)
			seal.ClearCookie(w, sessionCookie)
		default:
			slog.Info("session ended", "error", err)
			seal.ClearCookie(w, sessionCookie)
		}
		next.ServeHTTP(w, r)
	})
}

var errEnded = errors.New("the session was signed out or replaced")

// member returns the Member of the request's session. If it refreshed the
// session it sets the new cookie.
func (s *sessions) member(w http.ResponseWriter, r *http.Request) (auth.Member, error) {
	current, err := s.read(r)
	if err != nil {
		return auth.Member{}, err
	}
	if s.hasEnded(current) {
		return auth.Member{}, errEnded
	}
	tokens, err := s.signin.Refresh(r.Context(), current.Tokens)
	// The session may have ended meanwhile. It can still end between here and
	// the response. Then the browser keeps this cookie, which is refused.
	if s.hasEnded(current) {
		return auth.Member{}, errEnded
	}
	if err != nil {
		return auth.Member{}, err
	}
	if tokens != current.Tokens {
		if err := s.set(w, session{ID: current.ID, Tokens: tokens}); err != nil {
			return auth.Member{}, err
		}
	}
	identity, err := signin.ReadIdentity(tokens.IDToken)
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

func (s *sessions) hasEnded(current session) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ended := s.ended[current.ID]
	return ended
}

// read returns the session in the request's cookie, or http.ErrNoCookie.
func (s *sessions) read(r *http.Request) (session, error) {
	compressed, err := s.sealer.ReadCookie(r, sessionCookie)
	if err != nil {
		return session{}, err
	}
	var current session
	err = json.NewDecoder(flate.NewReader(bytes.NewReader(compressed))).Decode(&current)
	return current, err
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
	if err := s.sealer.SetCookie(w, sessionCookie, compressed.Bytes(), sessionLifetime); err != nil {
		return fmt.Errorf("set session cookie: %w (%d bytes: too many groups or too long claims)", err, compressed.Len())
	}
	return nil
}
