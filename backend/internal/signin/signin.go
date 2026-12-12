// Package signin signs people in at the identity provider. It runs the OIDC
// authorization code flow with PKCE for both apps. Each app keeps the tokens
// in a session of its own.
package signin

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/legendpak/foyer/backend/internal/seal"
)

// CallbackPath is where the identity provider sends the browser back to. The
// app calls Finish there.
const CallbackPath = "/auth/callback"

const (
	flowCookie   = "__Host-foyer_flow"
	flowLifetime = 10 * time.Minute

	// Longer return paths are dropped, so that the flow cookie stays small
	// enough for a browser to keep.
	maxReturnPath = 2048

	httpTimeout = 10 * time.Second
)

var (
	// ErrUnavailable means the identity provider couldn't be asked, or refused
	// the app rather than the person. The same call may succeed later.
	ErrUnavailable = errors.New("the identity provider is unavailable")
	// ErrDenied means the identity provider doesn't let the person use the app.
	ErrDenied = errors.New("the identity provider denied access")
)

// Config is an app's client at the identity provider.
type Config struct {
	Issuer       string // exactly as in the ID token's iss
	ClientID     string
	ClientSecret string

	Origin string           // the app's own origin, such as https://portal.example.com
	Keys   [][32]byte       // seal the flow cookie, current key first
	Now    func() time.Time // time.Now if nil
}

// Client signs people in to one app. It is safe for concurrent use.
type Client struct {
	config Config
	sealer *seal.Sealer
	http   *http.Client

	mu       sync.Mutex
	provider *provider // nil until discovery succeeds
}

// provider is what discovery returned.
type provider struct {
	oauth      oauth2.Config
	verifier   *oidc.IDTokenVerifier
	endSession string
}

// New returns a Client. It doesn't contact the identity provider: the first
// call that needs it does.
func New(config Config) (*Client, error) {
	sealer, err := seal.New(config.Keys)
	if err != nil {
		return nil, err
	}
	if config.Now == nil {
		config.Now = time.Now
	}
	return &Client{config: config, sealer: sealer, http: &http.Client{Timeout: httpTimeout}}, nil
}

// Options changes how a sign-in runs.
type Options struct {
	// ReturnPath is where the app wants to go afterwards. It may come from the
	// browser: anything but a path of the app becomes "/".
	ReturnPath string
	// PromptLogin makes the identity provider authenticate the person again.
	// The person can remove it on the way, so code that relies on it checks
	// Identity.AuthTime.
	PromptLogin bool
}

// Tokens are what the identity provider issued for a sign-in. The ID token has
// been checked.
type Tokens struct {
	ID      string
	Refresh string
}

// Result is a finished sign-in.
type Result struct {
	Tokens Tokens
	Options
}

// flow is the content of the flow cookie.
type flow struct {
	State, Nonce, Verifier string
	Expires                time.Time
	Options
}

// Start sets the flow cookie and redirects the browser to the identity
// provider. If it returns an error it has written nothing.
func (c *Client) Start(w http.ResponseWriter, r *http.Request, options Options) error {
	p, err := c.discover(r.Context())
	if err != nil {
		return err
	}
	options.ReturnPath = appPath(options.ReturnPath)
	f := flow{
		State:    rand.Text(),
		Nonce:    rand.Text(),
		Verifier: oauth2.GenerateVerifier(),
		Expires:  c.config.Now().Add(flowLifetime),
		Options:  options,
	}
	content, err := json.Marshal(f)
	if err != nil {
		return err
	}
	params := []oauth2.AuthCodeOption{oidc.Nonce(f.Nonce), oauth2.S256ChallengeOption(f.Verifier)}
	if options.PromptLogin {
		params = append(params, oauth2.SetAuthURLParam("prompt", "login"))
	}
	setFlowCookie(w, c.sealer.Seal(flowCookie, content), int(flowLifetime.Seconds()))
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, p.oauth.AuthCodeURL(f.State, params...), http.StatusSeeOther)
	return nil
}

// Finish handles the request to CallbackPath: it checks the flow, exchanges the
// code and checks the ID token. It clears the flow cookie and leaves the rest
// of the response to the caller. An error other than ErrDenied and
// ErrUnavailable means the callback can't be trusted.
func (c *Client) Finish(w http.ResponseWriter, r *http.Request) (Result, error) {
	setFlowCookie(w, "", -1)
	w.Header().Set("Cache-Control", "no-store")

	f, err := c.readFlow(r)
	if err != nil {
		return Result{}, err
	}
	query := r.URL.Query()
	if subtle.ConstantTimeCompare([]byte(query.Get("state")), []byte(f.State)) != 1 {
		return Result{}, errors.New("the callback's state doesn't match the sign-in")
	}
	if query.Has("iss") && query.Get("iss") != c.config.Issuer {
		return Result{}, errors.New("the callback names another issuer")
	}
	switch code := query.Get("error"); code {
	case "":
	case "access_denied":
		return Result{}, ErrDenied
	case "server_error", "temporarily_unavailable":
		return Result{}, fmt.Errorf("%w: it answered %s", ErrUnavailable, code)
	default:
		return Result{}, fmt.Errorf("the identity provider refused the sign-in: %q", code)
	}

	p, err := c.discover(r.Context())
	if err != nil {
		return Result{}, err
	}
	ctx := oidc.ClientContext(r.Context(), c.http)
	token, err := p.oauth.Exchange(ctx, query.Get("code"), oauth2.VerifierOption(f.Verifier))
	if err != nil {
		return Result{}, tokenError(err)
	}
	tokens, idToken, err := p.check(ctx, token)
	if err != nil {
		return Result{}, err
	}
	if subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(f.Nonce)) != 1 {
		return Result{}, errors.New("the ID token's nonce doesn't match the sign-in")
	}
	return Result{Tokens: tokens, Options: f.Options}, nil
}

// Refresh spends the refresh token and returns new tokens. The identity
// provider checks again that the person may use the app, and the new ID token
// has their current claims. After ErrUnavailable the same tokens may be tried
// again. After any other error the sign-in is over.
func (c *Client) Refresh(ctx context.Context, tokens Tokens) (Tokens, error) {
	p, err := c.discover(ctx)
	if err != nil {
		return Tokens{}, err
	}
	var old claims
	if err := old.read(tokens.ID); err != nil {
		return Tokens{}, err
	}
	ctx = oidc.ClientContext(ctx, c.http)
	token, err := p.oauth.TokenSource(ctx, &oauth2.Token{RefreshToken: tokens.Refresh}).Token()
	if err != nil {
		return Tokens{}, tokenError(err)
	}
	refreshed, idToken, err := p.check(ctx, token)
	if err != nil {
		return Tokens{}, err
	}
	if idToken.Subject != old.Sub {
		return Tokens{}, errors.New("the refreshed ID token is for another person")
	}
	if idToken.Nonce != "" && idToken.Nonce != old.Nonce {
		return Tokens{}, errors.New("the refreshed ID token is from another sign-in")
	}
	return refreshed, nil
}

// SignOutURL returns the identity provider's page that ends its own session.
func (c *Client) SignOutURL(ctx context.Context) (string, error) {
	p, err := c.discover(ctx)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(p.endSession)
	if err != nil || p.endSession == "" {
		return "", errors.New("the identity provider has no end-session endpoint")
	}
	query := u.Query()
	query.Set("client_id", c.config.ClientID)
	query.Set("post_logout_redirect_uri", c.config.Origin+"/")
	u.RawQuery = query.Encode()
	return u.String(), nil
}

// discover returns the identity provider's endpoints. It asks until it gets an
// answer, and keeps that one.
func (c *Client) discover(ctx context.Context) (*provider, error) {
	c.mu.Lock()
	known := c.provider
	c.mu.Unlock()
	if known != nil {
		return known, nil
	}
	discovered, err := oidc.NewProvider(oidc.ClientContext(ctx, c.http), c.config.Issuer)
	if err != nil {
		return nil, fmt.Errorf("%w: discovery: %w", ErrUnavailable, err)
	}
	var metadata struct {
		EndSession string `json:"end_session_endpoint"`
	}
	if err := discovered.Claims(&metadata); err != nil {
		return nil, fmt.Errorf("%w: discovery: %w", ErrUnavailable, err)
	}
	endpoint := discovered.Endpoint()
	// Detecting the style sends a refused request a second time, which could
	// spend a refresh token twice.
	endpoint.AuthStyle = oauth2.AuthStyleInHeader
	p := &provider{
		oauth: oauth2.Config{
			ClientID:     c.config.ClientID,
			ClientSecret: c.config.ClientSecret,
			Endpoint:     endpoint,
			RedirectURL:  c.config.Origin + CallbackPath,
			Scopes:       []string{oidc.ScopeOpenID, "profile", "email", "groups", oidc.ScopeOfflineAccess},
		},
		verifier:   discovered.Verifier(&oidc.Config{ClientID: c.config.ClientID, Now: c.config.Now}),
		endSession: metadata.EndSession,
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.provider == nil {
		c.provider = p
	}
	return c.provider, nil
}

// check checks the signature, iss, aud, exp and claims of the ID token in a
// token response.
func (p *provider) check(ctx context.Context, token *oauth2.Token) (Tokens, *oidc.IDToken, error) {
	raw, _ := token.Extra("id_token").(string)
	if raw == "" || token.RefreshToken == "" {
		return Tokens{}, nil, errors.New("the identity provider sent no ID token or no refresh token")
	}
	idToken, err := p.verifier.Verify(ctx, raw)
	if err != nil {
		return Tokens{}, nil, err
	}
	if _, err := ReadIdentity(raw); err != nil {
		return Tokens{}, nil, err
	}
	return Tokens{ID: raw, Refresh: token.RefreshToken}, idToken, nil
}

func (c *Client) readFlow(r *http.Request) (flow, error) {
	errNoFlow := errors.New("no sign-in is in progress in this browser")
	cookie, err := r.Cookie(flowCookie)
	if err != nil {
		return flow{}, errNoFlow
	}
	content, err := c.sealer.Open(flowCookie, cookie.Value)
	if err != nil {
		return flow{}, errNoFlow
	}
	var f flow
	if err := json.Unmarshal(content, &f); err != nil {
		return flow{}, err
	}
	if c.config.Now().After(f.Expires) {
		return flow{}, errors.New("the sign-in took too long")
	}
	return f, nil
}

func setFlowCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     flowCookie,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	})
}

// tokenError tells a refusal of the person from a fault that may pass.
func tokenError(err error) error {
	refused, ok := errors.AsType[*oauth2.RetrieveError](err)
	if !ok || refused.ErrorCode == "" {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	status := refused.Response.StatusCode
	switch {
	case refused.ErrorCode == "access_denied":
		return ErrDenied
	case status >= http.StatusInternalServerError, status == http.StatusTooManyRequests,
		refused.ErrorCode == "invalid_client", refused.ErrorCode == "unauthorized_client":
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	return err
}

// appPath returns p if it is a path of the app that a sign-in may return to,
// and "/" otherwise.
func appPath(p string) string {
	u, err := url.Parse(p)
	if err != nil || len(p) > maxReturnPath || u.Scheme != "" || u.Host != "" || u.User != nil ||
		!strings.HasPrefix(u.Path, "/") || strings.Contains(u.Path, "//") || strings.Contains(u.Path, `\`) {
		return "/"
	}
	// Returning to a sign-in would never end.
	if strings.HasPrefix(path.Clean(u.Path)+"/", "/auth/") {
		return "/"
	}
	return u.String()
}

// Identity is who an ID token is about.
type Identity struct {
	Sub, Username, DisplayName, Email string

	Groups   []string // names of identity-provider groups, unmapped
	AuthTime time.Time
}

// ReadIdentity returns the identity in an ID token without checking it. It is
// only for tokens that Finish or Refresh returned.
func ReadIdentity(idToken string) (Identity, error) {
	var c claims
	if err := c.read(idToken); err != nil {
		return Identity{}, err
	}
	identity := Identity{
		Sub:         c.Sub,
		Username:    c.Username,
		DisplayName: c.Name,
		Email:       c.Email,
		Groups:      c.Groups,
	}
	if c.AuthTime != 0 {
		identity.AuthTime = time.Unix(c.AuthTime, 0)
	}
	return identity, nil
}

type claims struct {
	Sub      string   `json:"sub"`
	Nonce    string   `json:"nonce"`
	Username string   `json:"preferred_username"`
	Name     string   `json:"name"`
	Email    string   `json:"email"`
	Groups   []string `json:"groups"`
	AuthTime int64    `json:"auth_time"`
}

func (c *claims) read(idToken string) error {
	parts := strings.Split(idToken, ".")
	if len(parts) != 3 {
		return errors.New("the ID token is malformed")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return errors.New("the ID token is malformed")
	}
	if err := json.Unmarshal(payload, c); err != nil {
		return fmt.Errorf("the ID token's claims: %w", err)
	}
	if c.Sub == "" {
		return errors.New("the ID token has no sub")
	}
	return nil
}
