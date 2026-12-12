// Package portal is the Portal's HTTP surface.
package portal

import (
	"encoding/json"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"time"

	"github.com/legendpak/foyer/backend/internal/auth"
	"github.com/legendpak/foyer/backend/internal/signin"
)

// Config is what the Portal needs.
type Config struct {
	Origin string // the Portal's https origin, as browsers send it

	Issuer       string // the identity provider
	ClientID     string
	ClientSecret string
	SessionKeys  [][32]byte // current key first

	// MapGroups maps the identity provider's groups claim to the Service
	// groups and Trust tiers of a Member.
	MapGroups func(claim []string) (serviceGroups, trustTiers []string)

	Now func() time.Time // time.Now if nil
}

type portal struct {
	signin   *signin.Client
	sessions *sessions
}

// New returns the Portal's handler: sign-in, the API, and app for every other
// path. It refuses unsafe requests from any other origin. It doesn't contact
// the identity provider.
func New(config Config, app http.Handler) (http.Handler, error) {
	if config.Now == nil {
		config.Now = time.Now
	}
	client, err := signin.New(signin.Config{
		Issuer:       config.Issuer,
		ClientID:     config.ClientID,
		ClientSecret: config.ClientSecret,
		Origin:       config.Origin,
		Keys:         config.SessionKeys,
		Now:          config.Now,
	})
	if err != nil {
		return nil, err
	}
	sessions, err := newSessions(client, config)
	if err != nil {
		return nil, err
	}
	p := &portal{signin: client, sessions: sessions}

	api := http.NewServeMux()
	api.Handle("GET /api/session", auth.RequireMember(http.HandlerFunc(getSession)))

	mux := http.NewServeMux()
	mux.HandleFunc("GET /auth/login", p.login)
	mux.HandleFunc("GET "+signin.CallbackPath, p.callback)
	mux.HandleFunc("POST /auth/logout", p.logout)
	mux.Handle("/auth/", http.NotFoundHandler())
	mux.Handle("/api/", sessions.load(api))
	mux.Handle("/", app)

	protection := http.NewCrossOriginProtection()
	if err := protection.AddTrustedOrigin(config.Origin); err != nil {
		return nil, err
	}
	return protection.Handler(mux), nil
}

// login starts a sign-in that returns to the path in the return parameter.
func (p *portal) login(w http.ResponseWriter, r *http.Request) {
	options := signin.Options{ReturnPath: r.URL.Query().Get("return")}
	if err := p.signin.Start(w, r, options); err != nil {
		refuseSignIn(w, err)
	}
}

func (p *portal) callback(w http.ResponseWriter, r *http.Request) {
	result, err := p.signin.Finish(w, r)
	if err != nil {
		refuseSignIn(w, err)
		return
	}
	if err := p.sessions.start(w, r, result.Tokens); err != nil {
		slog.Error("start session", "error", err)
		http.Error(w, "Signing in failed.", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, result.ReturnPath, http.StatusSeeOther)
}

func refuseSignIn(w http.ResponseWriter, err error) {
	slog.Warn("sign-in refused", "error", err)
	switch {
	case errors.Is(err, signin.ErrDenied):
		http.Error(w, "You don't have access to this site.", http.StatusForbidden)
	case errors.Is(err, signin.ErrUnavailable):
		http.Error(w, "Signing in isn't possible right now. Try again later.", http.StatusServiceUnavailable)
	default:
		http.Error(w, "Signing in failed. Open the site and try again.", http.StatusBadRequest)
	}
}

// logoutResponse is the answer to POST /auth/logout.
type logoutResponse struct {
	// URL is where the app sends the browser next, to end the identity
	// provider's own session.
	URL string `json:"url"`
}

func (p *portal) logout(w http.ResponseWriter, r *http.Request) {
	if media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || media != "application/json" {
		http.Error(w, "send JSON", http.StatusUnsupportedMediaType)
		return
	}
	p.sessions.end(w, r)
	url, err := p.signin.SignOutURL(r.Context())
	if err != nil {
		// The Portal's own session is over all the same.
		slog.Warn("sign out at the identity provider", "error", err)
		url = "/"
	}
	writeJSON(w, logoutResponse{URL: url})
}

// sessionResponse is the answer to GET /api/session.
type sessionResponse struct {
	Username      string   `json:"username"`
	DisplayName   string   `json:"displayName"`
	Email         string   `json:"email"`
	ServiceGroups []string `json:"serviceGroups"`
	TrustTiers    []string `json:"trustTiers"`
}

func getSession(w http.ResponseWriter, r *http.Request) {
	member, _ := auth.MemberFrom(r.Context())
	writeJSON(w, sessionResponse{
		Username:      member.Username,
		DisplayName:   member.DisplayName,
		Email:         member.Email,
		ServiceGroups: append([]string{}, member.ServiceGroups...), // never null
		TrustTiers:    append([]string{}, member.TrustTiers...),
	})
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		slog.Warn("write response", "error", err)
	}
}
