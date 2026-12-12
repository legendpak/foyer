package signin_test

import (
	"errors"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/legendpak/foyer/backend/internal/idptest"
	"github.com/legendpak/foyer/backend/internal/signin"
)

var ana = idptest.User{
	Sub: "u-1", Username: "ana", Name: "Ana Example", Email: "ana@example.test",
	Groups: []string{"media", "admin"},
}

// app is a minimal app that signs Members in. A finished sign-in is kept in
// result and err.
type app struct {
	t       *testing.T
	url     string
	idp     *idptest.IdP
	client  *signin.Client
	browser *http.Client
	clock   atomic.Int64
	options signin.Options

	result signin.Result
	err    error
}

func (a *app) now() time.Time          { return time.Unix(a.clock.Load(), 0) }
func (a *app) advance(d time.Duration) { a.clock.Add(int64(d / time.Second)) }

func newApp(t *testing.T) *app {
	t.Helper()
	a := &app{t: t}
	a.clock.Store(time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC).Unix())
	mux := http.NewServeMux()
	server := httptest.NewTLSServer(mux)
	t.Cleanup(server.Close)
	a.url = server.URL
	a.idp = idptest.Start(t, server.URL+signin.CallbackPath, a.now)
	a.idp.SignIn(ana)
	a.client = a.newClient(nil)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	a.browser = server.Client()
	a.browser.Jar = jar

	mux.HandleFunc("GET /start", func(w http.ResponseWriter, r *http.Request) {
		if err := a.client.Start(w, r, a.options); err != nil {
			t.Error(err)
		}
	})
	mux.HandleFunc("GET "+signin.CallbackPath, func(w http.ResponseWriter, r *http.Request) {
		a.result, a.err = a.client.Finish(w, r)
	})
	return a
}

func (a *app) newClient(change func(*signin.Config)) *signin.Client {
	a.t.Helper()
	config := signin.Config{
		Issuer: a.idp.Issuer, ClientID: idptest.ClientID, ClientSecret: idptest.ClientSecret,
		Origin: a.url, Keys: [][32]byte{{1}}, Now: a.now,
	}
	if change != nil {
		change(&config)
	}
	client, err := signin.New(config)
	if err != nil {
		a.t.Fatal(err)
	}
	return client
}

// page is where the browser ends up.
type page struct {
	url      string
	location string // where it would go next, if it was told not to
	cookies  []*http.Cookie
}

func (a *app) get(url string) page {
	a.t.Helper()
	req, err := http.NewRequestWithContext(a.t.Context(), http.MethodGet, url, nil)
	if err != nil {
		a.t.Fatal(err)
	}
	res, err := a.browser.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	if err := res.Body.Close(); err != nil {
		a.t.Fatal(err)
	}
	return page{res.Request.URL.String(), res.Header.Get("Location"), res.Cookies()}
}

func TestSignIn(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.options = signin.Options{ReturnPath: "/media?tab=new"}
	started := a.now()
	a.get(a.url + "/start")
	if a.err != nil {
		t.Fatal(a.err)
	}
	if a.result.ReturnPath != "/media?tab=new" || a.result.PromptLogin {
		t.Errorf("result = %+v", a.result)
	}
	want := signin.Identity{
		Sub: "u-1", Username: "ana", DisplayName: "Ana Example", Email: "ana@example.test",
		Groups: []string{"media", "admin"}, AuthTime: started,
	}
	got, err := signin.ReadIdentity(a.result.Tokens.IDToken)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("identity = %+v, %v, want %+v", got, err, want)
	}
	if a.result.Tokens.RefreshToken == "" {
		t.Error("no refresh token")
	}
	for _, request := range a.idp.Requests(idptest.AuthorizePath) {
		if got := request.Form.Get("scope"); got != "openid profile email groups offline_access" {
			t.Errorf("scope = %q", got)
		}
		if request.Form.Has("prompt") {
			t.Error("sent a prompt that wasn't asked for")
		}
	}
}

func TestPromptLogin(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.advance(time.Hour)
	a.options = signin.Options{PromptLogin: true}
	a.get(a.url + "/start")
	if a.err != nil {
		t.Fatal(a.err)
	}
	if !a.result.PromptLogin {
		t.Error("the result doesn't say the sign-in used prompt=login")
	}
	identity, err := signin.ReadIdentity(a.result.Tokens.IDToken)
	if err != nil || !identity.AuthTime.Equal(a.now()) {
		t.Errorf("auth time = %v, %v, want a new one at %v", identity.AuthTime, err, a.now())
	}
}

func TestReturnPathStaysInTheApp(t *testing.T) {
	t.Parallel()
	for path, want := range map[string]string{
		"":                               "/",
		"/":                              "/",
		"/docs/a b?x=/y#z":               "/docs/a%20b?x=/y#z",
		"docs":                           "/",
		"//attacker.example.test":        "/",
		"/\\attacker.example.test":       "/",
		"/\t/attacker.example.test":      "/",
		"/..//attacker.example.test":     "/",
		"https://attacker.example.test/": "/",
		"javascript:alert(1)":            "/",
		"/auth/login":                    "/",
		"/x/../auth/login":               "/",
		"/%61uth/login":                  "/",
		"/" + strings.Repeat("a", 4000):  "/",
		"/" + strings.Repeat("é", 1000):  "/", // three times as long when escaped
		"/?" + strings.Repeat("&", 1000): "/", // six times as long in JSON
	} {
		t.Run(path[:min(len(path), 20)], func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			a.options = signin.Options{ReturnPath: path}
			a.get(a.url + "/start")
			if a.err != nil {
				t.Fatal(a.err)
			}
			if a.result.ReturnPath != want {
				t.Errorf("return path = %q, want %q", a.result.ReturnPath, want)
			}
		})
	}
}

func TestFinishRefusesIDToken(t *testing.T) {
	t.Parallel()
	set := func(claim string, value any) func(*app) {
		return func(a *app) { a.idp.Tamper(func(claims map[string]any) { claims[claim] = value }) }
	}
	for name, tamper := range map[string]func(*app){
		"nonce":         set("nonce", "another"),
		"missing nonce": func(a *app) { a.idp.Tamper(func(c map[string]any) { delete(c, "nonce") }) },
		"iss":           set("iss", "https://id.example.test"),
		"aud":           set("aud", "another-client"),
		"expired":       func(a *app) { set("exp", a.now().Unix()-1)(a) },
		"signature":     func(a *app) { a.idp.Forge() },
		"no sub":        set("sub", ""),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			tamper(a)
			a.get(a.url + "/start")
			if a.err == nil || errors.Is(a.err, signin.ErrUnavailable) {
				t.Errorf("err = %v, want the ID token refused", a.err)
			}
			if a.result != (signin.Result{}) {
				t.Errorf("result = %+v", a.result)
			}
		})
	}
}

// callback starts a sign-in and returns the callback URL the identity provider
// sends the browser to, without following it.
func (a *app) callback() *url.URL {
	a.t.Helper()
	a.browser.CheckRedirect = func(req *http.Request, _ []*http.Request) error {
		if req.URL.Path == signin.CallbackPath {
			return http.ErrUseLastResponse
		}
		return nil
	}
	location, err := url.Parse(a.get(a.url + "/start").location)
	if err != nil {
		a.t.Fatal(err)
	}
	return location
}

func TestFinishRefusesCallback(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(*app, url.Values){
		"wrong state":   func(_ *app, q url.Values) { q.Set("state", "another") },
		"missing state": func(_ *app, q url.Values) { q.Del("state") },
		"wrong iss":     func(_ *app, q url.Values) { q.Set("iss", "https://id.example.test") },
		"late":          func(a *app, _ url.Values) { a.advance(10*time.Minute + time.Second) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			location := a.callback()
			query := location.Query()
			change(a, query)
			location.RawQuery = query.Encode()
			a.get(location.String())
			if a.err == nil {
				t.Error("the callback was accepted")
			}
			if sent := a.idp.Requests(idptest.TokenPath); len(sent) != 0 {
				t.Errorf("the code was exchanged: %v", sent)
			}
		})
	}
}

func TestFlowCookie(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	var flow []*http.Cookie
	a.browser.CheckRedirect = func(req *http.Request, _ []*http.Request) error {
		flow = append(flow, req.Response.Cookies()...)
		return nil
	}
	callback := a.get(a.url + "/start")
	if a.err != nil || len(flow) != 1 {
		t.Fatalf("err = %v, cookies = %v", a.err, flow)
	}
	c := flow[0]
	if c.Name != "__Host-foyer_flow" || !c.HttpOnly || !c.Secure || c.Path != "/" || c.Domain != "" ||
		c.SameSite != http.SameSiteLaxMode || c.MaxAge != 600 {
		t.Errorf("flow cookie = %v", c)
	}
	if cleared := callback.cookies; len(cleared) != 1 || cleared[0].Name != c.Name || cleared[0].MaxAge >= 0 {
		t.Errorf("the callback set %v, want the flow cookie cleared", cleared)
	}

	// The same callback again, now without its flow cookie.
	a.get(callback.url)
	if a.err == nil {
		t.Error("the callback was accepted twice")
	}
}

func TestFinishWhenAccessIsDenied(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.idp.Deny()
	a.get(a.url + "/start")
	if !errors.Is(a.err, signin.ErrDenied) {
		t.Errorf("err = %v, want ErrDenied", a.err)
	}
}

func TestStartWhenIdentityProviderIsDown(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.idp.SetDown()
	start := func() error {
		return a.client.Start(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil), signin.Options{})
	}
	if err := start(); !errors.Is(err, signin.ErrUnavailable) {
		t.Errorf("err = %v, want ErrUnavailable", err)
	}
	a.idp.SetUp()
	if err := start(); err != nil {
		t.Errorf("after it came back: %v", err)
	}
}

func TestRefresh(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	signedIn := a.now()
	a.get(a.url + "/start")
	if a.err != nil {
		t.Fatal(a.err)
	}
	a.advance(time.Hour)
	changed := ana
	changed.Groups = []string{"photos"}
	a.idp.Update(changed)
	tokens, err := a.client.Refresh(t.Context(), a.result.Tokens)
	if err != nil {
		t.Fatal(err)
	}
	identity, err := signin.ReadIdentity(tokens.IDToken)
	if err != nil || !reflect.DeepEqual(identity.Groups, []string{"photos"}) || !identity.AuthTime.Equal(signedIn) {
		t.Errorf("identity = %+v, %v", identity, err)
	}
	if tokens.RefreshToken == "" || tokens.RefreshToken == a.result.Tokens.RefreshToken {
		t.Error("the refresh token wasn't replaced")
	}
}

func TestRefreshErrors(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		change      func(*app)
		unavailable bool // the same tokens may be tried again
	}{
		"disabled":      {func(a *app) { u := ana; u.Disabled = true; a.idp.Update(u) }, false},
		"not allowed":   {func(a *app) { u := ana; u.NotAllowed = true; a.idp.Update(u) }, false},
		"removed":       {func(a *app) { a.idp.Remove(ana.Sub) }, false},
		"another user":  {func(a *app) { a.idp.Tamper(func(c map[string]any) { c["sub"] = "u-2" }) }, false},
		"another nonce": {func(a *app) { a.idp.Tamper(func(c map[string]any) { c["nonce"] = "another" }) }, false},
		"forged":        {func(a *app) { a.idp.Forge() }, false},
		"down":          {func(a *app) { a.idp.SetDown() }, true},
		"wrong client secret": {func(a *app) {
			a.client = a.newClient(func(c *signin.Config) { c.ClientSecret = "old" })
		}, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			a.get(a.url + "/start")
			if a.err != nil {
				t.Fatal(a.err)
			}
			a.advance(time.Hour)
			tt.change(a)
			_, err := a.client.Refresh(t.Context(), a.result.Tokens)
			if err == nil || errors.Is(err, signin.ErrUnavailable) != tt.unavailable {
				t.Errorf("err = %v, want ErrUnavailable: %v", err, tt.unavailable)
			}
			if sent := a.idp.Refreshes(); len(sent) != 1 {
				t.Errorf("sent the refresh token %d times", len(sent))
			}
		})
	}
}

func TestRefreshWaits15Minutes(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.get(a.url + "/start")
	if a.err != nil {
		t.Fatal(a.err)
	}
	for _, step := range []struct {
		wait time.Duration
		sent int
	}{{15 * time.Minute, 0}, {time.Second, 1}} {
		a.advance(step.wait)
		if _, err := a.client.Refresh(t.Context(), a.result.Tokens); err != nil {
			t.Fatal(err)
		}
		if sent := a.idp.Refreshes(); len(sent) != step.sent {
			t.Errorf("sent the refresh token %d times, want %d", len(sent), step.sent)
		}
	}
}

// A refresh token is spent before the new ID token is checked, so the keys must
// be there first.
func TestKeysUnavailable(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.idp.SetDown(idptest.KeysPath)
	a.get(a.url + "/start")
	if !errors.Is(a.err, signin.ErrUnavailable) {
		t.Errorf("sign-in: err = %v, want ErrUnavailable", a.err)
	}
	a.idp.SetUp()
	// For a moment after a failed fetch, go-oidc answers others with its error.
	eventually(t, func() error {
		a.get(a.url + "/start")
		return a.err
	})

	a.advance(2 * time.Hour) // the ID token has expired too
	a.idp.SetDown(idptest.KeysPath)
	restarted := a.newClient(nil)
	if _, err := restarted.Refresh(t.Context(), a.result.Tokens); !errors.Is(err, signin.ErrUnavailable) {
		t.Errorf("refresh: err = %v, want ErrUnavailable", err)
	}
	if sent := a.idp.Refreshes(); len(sent) != 0 {
		t.Error("spent the refresh token")
	}
	a.idp.SetUp()
	eventually(t, func() error {
		_, err := restarted.Refresh(t.Context(), a.result.Tokens)
		return err
	})
}

// eventually calls try until it succeeds, for up to 5 seconds.
func eventually(t *testing.T, try func() error) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for err := try(); err != nil; err = try() {
		if time.Now().After(deadline) {
			t.Fatal(err)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestLaterSignInSurvivesCallbackOfEarlierOne(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	first, second := a.callback(), a.callback()
	a.get(first.String())
	if a.err == nil {
		t.Error("the first sign-in finished with the second's flow")
	}
	a.get(second.String())
	if a.err != nil {
		t.Errorf("the second sign-in: %v", a.err)
	}
}

func TestSignOutURL(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	got, err := a.client.SignOutURL(t.Context())
	want := a.idp.Issuer + idptest.EndSessionPath + "?" + url.Values{
		"client_id":                {idptest.ClientID},
		"post_logout_redirect_uri": {a.url + "/"},
	}.Encode()
	if err != nil || got != want {
		t.Errorf("SignOutURL = %q, %v, want %q", got, err, want)
	}
}

func TestNewRefusesConfig(t *testing.T) {
	t.Parallel()
	if _, err := signin.New(signin.Config{}); err == nil {
		t.Error("New accepted a configuration without keys")
	}
}
