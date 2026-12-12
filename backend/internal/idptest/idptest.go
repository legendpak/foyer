// Package idptest fakes the OIDC half of the identity provider for tests:
// discovery, keys, authorization, the token endpoint with rotating refresh
// tokens, and the end-session endpoint.
package idptest

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

// The one client the fake knows.
const (
	ClientID     = "foyer-client"
	ClientSecret = "client secret/+"
)

// Paths of the fake's endpoints, to compare with Request.Path.
const (
	KeysPath       = "/keys"
	AuthorizePath  = "/authorize"
	TokenPath      = "/token" //nolint:gosec // Not a credential.
	EndSessionPath = "/end-session"
)

const (
	discoveryPath = "/.well-known/openid-configuration"
	keyID         = "key-1"
)

// User is a user of the fake.
type User struct {
	Sub, Username, Name, Email string
	DisplayName                string // the claim is left out if empty
	Groups                     []string

	Disabled   bool // refused with invalid_grant
	NotAllowed bool // in none of the client's groups: refused with access_denied
}

// Request is one request the fake received.
type Request struct {
	Method, Path string
	Form         url.Values // the query and the body
}

// IdP is a running fake. Its methods are safe for concurrent use.
type IdP struct {
	Issuer string

	callback string
	now      func() time.Time

	mu       sync.Mutex
	users    map[string]User
	current  string // the sub of the user at the browser
	authTime time.Time
	codes    map[string]grant
	refresh  map[string]grant
	requests []Request
	down     map[string]bool // by path
	tamper   func(claims map[string]any)
	forge    bool
	denied   bool
	held     chan struct{}
}

type grant struct {
	sub, nonce, challenge string
	authTime              time.Time
}

// Start runs a fake that sends browsers back to callback and takes the time
// from now. It stops when the test ends.
func Start(t testing.TB, callback string, now func() time.Time) *IdP {
	t.Helper()
	p := &IdP{
		callback: callback,
		now:      now,
		users:    map[string]User{},
		codes:    map[string]grant{},
		refresh:  map[string]grant{},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+discoveryPath, p.discovery)
	mux.HandleFunc("GET "+KeysPath, p.keys)
	mux.HandleFunc("GET "+AuthorizePath, p.authorize)
	mux.HandleFunc("POST "+TokenPath, p.token)
	mux.HandleFunc("GET "+EndSessionPath, func(http.ResponseWriter, *http.Request) {})
	server := httptest.NewServer(p.record(mux))
	t.Cleanup(server.Close)
	p.Issuer = server.URL
	return p
}

// SignIn makes user the one who is signed in at the fake, authenticated now.
func (p *IdP) SignIn(user User) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.users[user.Sub] = user
	p.current = user.Sub
	p.authTime = p.now()
}

// Update replaces the user with the same Sub.
func (p *IdP) Update(user User) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.users[user.Sub] = user
}

// Remove deletes the user.
func (p *IdP) Remove(sub string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.users, sub)
}

// SetDown makes the endpoints at paths answer 503, or every endpoint if there
// are none. SetUp ends that.
func (p *IdP) SetDown(paths ...string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(paths) == 0 {
		paths = []string{discoveryPath, KeysPath, AuthorizePath, TokenPath, EndSessionPath}
	}
	p.down = map[string]bool{}
	for _, path := range paths {
		p.down[path] = true
	}
}

// SetUp makes every endpoint answer again.
func (p *IdP) SetUp() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.down = nil
}

// Deny makes the authorization endpoint answer access_denied.
func (p *IdP) Deny() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.denied = true
}

// Tamper lets change edit the claims of every ID token before it is signed.
func (p *IdP) Tamper(change func(claims map[string]any)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.tamper = change
}

// Forge signs ID tokens with a key that isn't in the key set, under the key ID
// of the one that is.
func (p *IdP) Forge() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.forge = true
}

// HoldRefreshes makes refresh requests wait for an answer until release is
// called.
func (p *IdP) HoldRefreshes() (release func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	held := make(chan struct{})
	p.held = held
	return sync.OnceFunc(func() {
		p.mu.Lock()
		p.held = nil
		p.mu.Unlock()
		close(held)
	})
}

// Requests returns what the fake received on path, or everything if path is
// empty.
func (p *IdP) Requests(path string) []Request {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(p.requests), func(r Request) bool {
		return path != "" && r.Path != path
	})
}

// Refreshes returns the refresh requests the fake received.
func (p *IdP) Refreshes() []Request {
	return slices.DeleteFunc(p.Requests(TokenPath), func(r Request) bool {
		return r.Form.Get("grant_type") != "refresh_token"
	})
}

func (p *IdP) record(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		p.mu.Lock()
		p.requests = append(p.requests, Request{r.Method, r.URL.Path, maps.Clone(r.Form)})
		down := p.down[r.URL.Path]
		p.mu.Unlock()
		if down {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// discovery lists the endpoints the real identity provider does. There is no
// revocation endpoint among them.
func (p *IdP) discovery(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer":                                p.Issuer,
		"authorization_endpoint":                p.Issuer + AuthorizePath,
		"token_endpoint":                        p.Issuer + TokenPath,
		"end_session_endpoint":                  p.Issuer + EndSessionPath,
		"jwks_uri":                              p.Issuer + KeysPath,
		"id_token_signing_alg_values_supported": []string{"RS256"},
		"authorization_response_iss_parameter_supported": true,
	})
}

func (p *IdP) keys(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, jose.JSONWebKeySet{Keys: []jose.JSONWebKey{
		{Key: signingKey().Public(), KeyID: keyID, Algorithm: "RS256", Use: "sig"},
	}})
}

func (p *IdP) authorize(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	form := r.Form
	if form.Get("client_id") != ClientID || form.Get("redirect_uri") != p.callback {
		http.Error(w, "unknown client or callback", http.StatusBadRequest)
		return
	}
	answer := url.Values{"state": {form.Get("state")}, "iss": {p.Issuer}}
	scopes := strings.Fields(form.Get("scope"))
	switch {
	case p.denied:
		answer.Set("error", "access_denied")
	case form.Get("response_type") != "code",
		form.Get("code_challenge_method") != "S256",
		form.Get("code_challenge") == "",
		!slices.Contains(scopes, "openid"), !slices.Contains(scopes, "offline_access"):
		answer.Set("error", "invalid_request")
	default:
		if form.Get("prompt") == "login" {
			p.authTime = p.now()
		}
		code := rand.Text()
		p.codes[code] = grant{p.current, form.Get("nonce"), form.Get("code_challenge"), p.authTime}
		answer.Set("code", code)
	}
	http.Redirect(w, r, p.callback+"?"+answer.Encode(), http.StatusFound)
}

func (p *IdP) token(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	held := p.held
	p.mu.Unlock()
	if held != nil && r.Form.Get("grant_type") == "refresh_token" {
		<-held
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	id, secret, _ := r.BasicAuth()
	id, _ = url.QueryUnescape(id)
	secret, _ = url.QueryUnescape(secret)
	if id != ClientID || secret != ClientSecret {
		refuse(w, http.StatusUnauthorized, "invalid_client")
		return
	}
	var g grant
	var ok bool
	switch r.Form.Get("grant_type") {
	case "authorization_code":
		code := r.Form.Get("code")
		g, ok = p.codes[code]
		delete(p.codes, code)
		sum := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
		ok = ok && r.Form.Get("redirect_uri") == p.callback &&
			base64.RawURLEncoding.EncodeToString(sum[:]) == g.challenge
	case "refresh_token":
		token := r.Form.Get("refresh_token")
		g, ok = p.refresh[token]
		delete(p.refresh, token)
	}
	user, exists := p.users[g.sub]
	switch {
	case !ok, !exists, user.Disabled:
		refuse(w, http.StatusBadRequest, "invalid_grant")
		return
	case user.NotAllowed:
		refuse(w, http.StatusForbidden, "access_denied")
		return
	}
	refresh := rand.Text() + rand.Text() + "." + rand.Text() + rand.Text()
	p.refresh[refresh] = g
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token":  rand.Text(),
		"token_type":    "bearer",
		"expires_in":    3600,
		"refresh_token": refresh,
		"id_token":      p.idToken(user, g),
	})
}

// idToken makes a token with the claims the real identity provider sends.
func (p *IdP) idToken(user User, g grant) string {
	now := p.now()
	claims := map[string]any{
		"iss":                p.Issuer,
		"aud":                []string{ClientID},
		"sub":                user.Sub,
		"iat":                now.Unix(),
		"exp":                now.Add(time.Hour).Unix(),
		"auth_time":          g.authTime.Unix(),
		"rat":                g.authTime.Unix(),
		"jti":                "7f1a3c52-9d0e-4b86-a7c4-2e5d8f60b913",
		"at_hash":            "kQ3vX9mZr7LpT2wYb8NcUg",
		"nonce":              g.nonce,
		"amr":                []string{"phr"},
		"type":               "id-token",
		"name":               user.Name,
		"given_name":         user.Name,
		"family_name":        "",
		"preferred_username": user.Username,
		"picture":            p.Issuer + "/pictures/" + user.Sub + ".png",
		"email":              user.Email,
		"email_verified":     true,
		"groups":             user.Groups,
	}
	if user.DisplayName != "" {
		claims["display_name"] = user.DisplayName
	}
	if p.tamper != nil {
		p.tamper(claims)
	}
	key := signingKey()
	if p.forge {
		key = otherKey()
	}
	signer, err := jose.NewSigner(
		jose.SigningKey{Algorithm: jose.RS256, Key: jose.JSONWebKey{Key: key, KeyID: keyID}},
		(&jose.SignerOptions{}).WithType("JWT"),
	)
	if err != nil {
		panic(err)
	}
	token, err := jwt.Signed(signer).Claims(claims).Serialize()
	if err != nil {
		panic(err)
	}
	return token
}

var (
	signingKey = sync.OnceValue(newKey)
	otherKey   = sync.OnceValue(newKey)
)

func newKey() *rsa.PrivateKey {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return key
}

func refuse(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		panic(err)
	}
}
