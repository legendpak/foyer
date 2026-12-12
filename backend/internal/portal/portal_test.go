package portal_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/legendpak/foyer/backend/internal/idptest"
	"github.com/legendpak/foyer/backend/internal/portal"
)

const sessionCookie = "__Host-foyer_session"

var ana = idptest.User{
	Sub: "u-1", Username: "ana", Name: "Ana Example", Email: "ana@example.test",
	Groups: []string{"media", "foyer-tier-basic", "admin"},
}

// mapGroups is the mapping in the Service catalog decision's example.
func mapGroups(claim []string) (serviceGroups, trustTiers []string) {
	for _, group := range claim {
		switch group {
		case "media", "photos":
			serviceGroups = append(serviceGroups, group)
		case "foyer-tier-basic":
			trustTiers = append(trustTiers, "basic")
		}
	}
	return serviceGroups, trustTiers
}

// site is a running Portal, its identity provider and one browser.
type site struct {
	t       *testing.T
	url     string
	config  portal.Config
	idp     *idptest.IdP
	browser *http.Client
	clock   atomic.Int64
}

func (s *site) now() time.Time          { return time.Unix(s.clock.Load(), 0) }
func (s *site) advance(d time.Duration) { s.clock.Add(int64(d / time.Second)) }

func newSite(t *testing.T) *site {
	t.Helper()
	s := &site{t: t}
	s.clock.Store(time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC).Unix())
	var handler atomic.Pointer[http.Handler]
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		(*handler.Load()).ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	s.url = server.URL
	s.idp = idptest.Start(t, s.url+"/auth/callback", s.now)
	s.idp.SignIn(ana)
	s.config = portal.Config{
		Origin: s.url, Issuer: s.idp.Issuer, ClientID: idptest.ClientID, ClientSecret: idptest.ClientSecret,
		SessionKeys: [][32]byte{{1}}, MapGroups: mapGroups, Now: s.now,
	}
	h := s.newPortal(s.config)
	handler.Store(&h)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	s.browser = server.Client()
	s.browser.Jar = jar
	return s
}

func (s *site) newPortal(config portal.Config) http.Handler {
	s.t.Helper()
	handler, err := portal.New(config, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "the app")
	}))
	if err != nil {
		s.t.Fatal(err)
	}
	return handler
}

type response struct {
	status  int
	url     string // after redirects
	header  http.Header
	cookies []*http.Cookie
	body    string
}

// send sends a request as the browser and reads the answer. It may run outside
// the test's goroutine.
func (s *site) send(method, path, body string, header map[string]string) response {
	req, err := http.NewRequestWithContext(s.t.Context(), method, s.url+path, strings.NewReader(body))
	if err != nil {
		s.t.Error(err)
		return response{}
	}
	for name, value := range header {
		req.Header.Set(name, value)
	}
	res, err := s.browser.Do(req)
	if err != nil {
		s.t.Error(err)
		return response{}
	}
	defer func() { _ = res.Body.Close() }()
	content, err := io.ReadAll(res.Body)
	if err != nil {
		s.t.Error(err)
	}
	return response{res.StatusCode, res.Request.URL.String(), res.Header, res.Cookies(), string(content)}
}

func (s *site) get(path string) response { return s.send(http.MethodGet, path, "", nil) }

func (s *site) signIn() {
	s.t.Helper()
	if res := s.get("/auth/login"); res.status != http.StatusOK {
		s.t.Fatalf("sign-in: status = %d, body = %q", res.status, res.body)
	}
}

// waitForRefresh waits until a refresh has reached the identity provider.
func (s *site) waitForRefresh() {
	s.t.Helper()
	for deadline := time.Now().Add(5 * time.Second); len(s.idp.Refreshes()) == 0; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			s.t.Fatal("no refresh")
		}
	}
}

func (s *site) signOut() response {
	return s.send(http.MethodPost, "/auth/logout", "{}", map[string]string{"Content-Type": "application/json"})
}

// sessionCookie returns the value of the browser's session cookie, or "".
func (s *site) sessionCookie() string {
	s.t.Helper()
	u, err := url.Parse(s.url)
	if err != nil {
		s.t.Fatal(err)
	}
	for _, cookie := range s.browser.Jar.Cookies(u) {
		if cookie.Name == sessionCookie {
			return cookie.Value
		}
	}
	return ""
}

func (s *site) setSessionCookie(value string) {
	s.t.Helper()
	u, err := url.Parse(s.url)
	if err != nil {
		s.t.Fatal(err)
	}
	s.browser.Jar.SetCookies(u, []*http.Cookie{{
		Name: sessionCookie, Value: value, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode,
	}})
}

func (s *site) wantSession(status int, body string) {
	s.t.Helper()
	res := s.get("/api/session")
	if res.status != status || strings.TrimSpace(res.body) != body {
		s.t.Errorf("GET /api/session = %d %s, want %d %s", res.status, res.body, status, body)
	}
}

const (
	anaSession = `{"username":"ana","displayName":"Ana Example","email":"ana@example.test","serviceGroups":["media"],"trustTiers":["basic"]}`
	noSession  = "sign in first"
)

func TestSignIn(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.wantSession(http.StatusUnauthorized, noSession)

	res := s.get("/auth/login?return=" + url.QueryEscape("/media?tab=new"))
	if res.status != http.StatusOK || res.url != s.url+"/media?tab=new" || res.body != "the app" {
		t.Errorf("after signing in the browser is at %s with %d %q", res.url, res.status, res.body)
	}
	s.wantSession(http.StatusOK, anaSession)
	if sent := s.idp.Refreshes(); len(sent) != 0 {
		t.Errorf("refreshed a new session: %v", sent)
	}
}

func TestSessionWithoutGroups(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.idp.SignIn(idptest.User{Sub: "u-2", Username: "ben"})
	s.signIn()
	s.wantSession(http.StatusOK, `{"username":"ben","displayName":"","email":"","serviceGroups":[],"trustTiers":[]}`)
}

func TestSessionCookie(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	var cookies []*http.Cookie
	s.browser.CheckRedirect = func(req *http.Request, _ []*http.Request) error {
		cookies = append(cookies, req.Response.Cookies()...)
		return nil
	}
	s.signIn()
	i := slices.IndexFunc(cookies, func(c *http.Cookie) bool { return c.Name == sessionCookie })
	if i < 0 {
		t.Fatalf("no session cookie in %v", cookies)
	}
	c := cookies[i]
	if !c.HttpOnly || !c.Secure || c.Path != "/" || c.Domain != "" || c.SameSite != http.SameSiteLaxMode || c.MaxAge != 30*24*60*60 {
		t.Errorf("session cookie = %v", c)
	}
}

// A browser keeps a cookie of up to 4096 bytes.
func TestSessionCookieFitsManyGroups(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	user := ana
	user.Sub = "0b9f8a6e-3c1d-4f7a-9e52-6d8c7b1a2f34"
	for i := range 60 {
		user.Groups = append(user.Groups, fmt.Sprintf("%s-members-%d", []string{"library", "household", "workshop"}[i%3], i*7919))
	}
	s.idp.SignIn(user)
	s.signIn()
	s.wantSession(http.StatusOK, anaSession)
	s.advance(16 * time.Minute)
	res := s.get("/api/session")
	if len(res.cookies) != 1 || res.cookies[0].Name != sessionCookie {
		t.Fatalf("cookies = %v", res.cookies)
	}
	size := len(res.header.Get("Set-Cookie"))
	t.Logf("the cookie is %d bytes", size)
	if size > 4096 {
		t.Errorf("the cookie is %d bytes", size)
	}
}

func TestSignInRefusesSessionTooLargeForCookie(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	user := ana
	for i := range 1000 {
		user.Groups = append(user.Groups, fmt.Sprintf("group-%d", i*7919))
	}
	s.idp.SignIn(user)
	if res := s.get("/auth/login"); res.status != http.StatusInternalServerError {
		t.Errorf("status = %d, want an error the operator sees", res.status)
	}
}

func TestRefusedSignInStartsNoSession(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		change func(*site)
		status int
	}{
		"forged ID token":                {func(s *site) { s.idp.Forge() }, http.StatusBadRequest},
		"access denied":                  {func(s *site) { s.idp.Deny() }, http.StatusForbidden},
		"in none of the client's groups": {func(s *site) { u := ana; u.NotAllowed = true; s.idp.SignIn(u) }, http.StatusForbidden},
		"provider is down":               {func(s *site) { s.idp.SetDown() }, http.StatusServiceUnavailable},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newSite(t)
			tt.change(s)
			if res := s.get("/auth/login"); res.status != tt.status {
				t.Errorf("status = %d, want %d", res.status, tt.status)
			}
			if s.sessionCookie() != "" {
				t.Error("the browser has a session")
			}
		})
	}
}

func TestGroupChangeReachesSessionWithin15Minutes(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.signIn()
	changed := ana
	changed.Groups = []string{"photos"}
	s.idp.Update(changed)

	s.advance(15 * time.Minute)
	s.wantSession(http.StatusOK, anaSession)
	s.advance(time.Second)
	const changedSession = `{"username":"ana","displayName":"Ana Example","email":"ana@example.test","serviceGroups":["photos"],"trustTiers":[]}`
	s.wantSession(http.StatusOK, changedSession)

	// Each refresh uses the refresh token of the one before.
	for range 3 {
		s.advance(16 * time.Minute)
		s.wantSession(http.StatusOK, changedSession)
	}
	if sent := s.idp.Refreshes(); len(sent) != 4 {
		t.Errorf("refreshed %d times, want 4", len(sent))
	}
}

func TestMemberWithoutAccessIsSignedOutWithin15Minutes(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(*site){
		"disabled":    func(s *site) { u := ana; u.Disabled = true; s.idp.Update(u) },
		"not allowed": func(s *site) { u := ana; u.NotAllowed = true; s.idp.Update(u) },
		"removed":     func(s *site) { s.idp.Remove(ana.Sub) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newSite(t)
			s.signIn()
			change(s)
			s.advance(15*time.Minute + time.Second)
			s.wantSession(http.StatusUnauthorized, noSession)
			if s.sessionCookie() != "" {
				t.Error("the browser still has a session cookie")
			}
		})
	}
}

func TestSessionSurvivesIdentityProviderOutage(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.signIn()
	s.idp.SetDown()
	s.wantSession(http.StatusOK, anaSession)
	s.advance(16 * time.Minute)
	if res := s.get("/api/session"); res.status != http.StatusServiceUnavailable {
		t.Errorf("status = %d: the Member can't be checked", res.status)
	}
	s.idp.SetUp()
	s.wantSession(http.StatusOK, anaSession)
}

func TestConcurrentRequestsSpendRefreshTokenOnce(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.signIn()
	stale := s.sessionCookie()
	s.advance(16 * time.Minute)

	release := s.idp.HoldRefreshes()
	defer release()
	var requests sync.WaitGroup
	for range 10 {
		requests.Go(func() {
			if res := s.get("/api/session"); res.status != http.StatusOK {
				t.Errorf("status = %d", res.status)
			}
		})
	}
	s.waitForRefresh()
	release()
	requests.Wait()

	// One that the browser sent before it had the new cookie.
	s.setSessionCookie(stale)
	s.wantSession(http.StatusOK, anaSession)
	if sent := s.idp.Refreshes(); len(sent) != 1 {
		t.Errorf("sent the refresh token %d times", len(sent))
	}

	// Every one of them got a session that works from here on.
	s.advance(16 * time.Minute)
	s.wantSession(http.StatusOK, anaSession)
}

// A browser that goes away during a refresh never gets the new cookie, and the
// old one's refresh token is spent.
func TestAbandonedRefreshKeepsSession(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.signIn()
	s.advance(16 * time.Minute)
	release := s.idp.HoldRefreshes()
	defer release()
	ctx, leave := context.WithCancel(t.Context())
	defer leave()
	var abandoned sync.WaitGroup
	abandoned.Go(func() {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.url+"/api/session", nil)
		if err != nil {
			t.Error(err)
			return
		}
		if res, err := s.browser.Do(req); err == nil {
			_ = res.Body.Close()
			t.Error("the request wasn't abandoned")
		}
	})
	s.waitForRefresh()
	leave()
	abandoned.Wait()
	// Give the Portal time to notice that the browser has gone.
	time.Sleep(50 * time.Millisecond)
	release()

	s.wantSession(http.StatusOK, anaSession)
	if sent := s.idp.Refreshes(); len(sent) != 1 {
		t.Errorf("sent the refresh token %d times", len(sent))
	}
}

func TestUnreadableSessionCookieIsCleared(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.setSessionCookie("sealed-with-a-lost-key")
	s.wantSession(http.StatusUnauthorized, noSession)
	if s.sessionCookie() != "" {
		t.Error("the browser still has the cookie")
	}
}

func TestSignOut(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.signIn()
	copied := s.sessionCookie()
	res := s.signOut()
	var got struct{ URL string }
	if err := json.Unmarshal([]byte(res.body), &got); err != nil || res.status != http.StatusOK {
		t.Fatalf("sign-out = %d %q, %v", res.status, res.body, err)
	}
	want := s.idp.Issuer + "/end-session?client_id=foyer-client&post_logout_redirect_uri=" + url.QueryEscape(s.url+"/")
	if got.URL != want {
		t.Errorf("url = %q, want %q", got.URL, want)
	}
	if s.sessionCookie() != "" {
		t.Error("the browser still has a session cookie")
	}
	s.wantSession(http.StatusUnauthorized, noSession)
	s.setSessionCookie(copied)
	s.wantSession(http.StatusUnauthorized, noSession)

	for _, request := range s.idp.Requests("") {
		if strings.Contains(request.Path, "revo") {
			t.Errorf("called %s", request.Path)
		}
	}
}

func TestSignOutWhileSessionRefreshes(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.signIn()
	s.advance(16 * time.Minute)
	release := s.idp.HoldRefreshes()
	defer release()
	var late sync.WaitGroup
	late.Go(func() {
		if res := s.get("/api/session"); res.status != http.StatusUnauthorized {
			t.Errorf("status = %d after sign-out", res.status)
		} else if len(res.cookies) != 0 {
			// The Member may have signed in again by now.
			t.Errorf("the late answer changes the browser's cookies: %v", res.cookies)
		}
	})
	s.waitForRefresh()
	if res := s.signOut(); res.status != http.StatusOK {
		t.Errorf("sign-out = %d", res.status)
	}
	release()
	late.Wait()
	if s.sessionCookie() != "" {
		t.Error("the refresh brought the session back")
	}
}

// A request of the old session that is still waiting for a refresh must not
// touch the cookie of the new one.
func TestNewSignInWhileOldSessionRefreshes(t *testing.T) {
	t.Parallel()
	ben := idptest.User{Sub: "u-2", Username: "ben"}
	const benSession = `{"username":"ben","displayName":"","email":"","serviceGroups":[],"trustTiers":[]}`
	for name, disabled := range map[string]bool{"refreshed": false, "refused": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newSite(t)
			s.signIn()
			old := s.sessionCookie()
			s.advance(16 * time.Minute)
			release := s.idp.HoldRefreshes()
			defer release()
			var late sync.WaitGroup
			late.Go(func() {
				if res := s.get("/api/session"); res.status != http.StatusUnauthorized || len(res.cookies) != 0 {
					t.Errorf("late answer: status = %d, cookies = %v", res.status, res.cookies)
				}
			})
			s.waitForRefresh()
			s.idp.SignIn(ben)
			s.signIn()
			user := ana
			user.Disabled = disabled
			s.idp.Update(user)
			release()
			late.Wait()
			s.wantSession(http.StatusOK, benSession)

			// One with the old cookie that arrives after all that.
			current := s.sessionCookie()
			s.setSessionCookie(old)
			if res := s.get("/api/session"); res.status != http.StatusUnauthorized || len(res.cookies) != 0 {
				t.Errorf("later answer: status = %d, cookies = %v", res.status, res.cookies)
			}
			s.setSessionCookie(current)
			s.wantSession(http.StatusOK, benSession)
		})
	}
}

func TestDisplayName(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	user := ana
	user.DisplayName = "Annie"
	s.idp.SignIn(user)
	s.signIn()
	s.wantSession(http.StatusOK, strings.Replace(anaSession, "Ana Example", "Annie", 1))
}

func TestSignOutWhenIdentityProviderIsDown(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.signIn()
	// Another instance, which hasn't discovered the endpoints.
	s.idp.SetDown()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/auth/logout", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Cookie", sessionCookie+"="+s.sessionCookie())
	res := httptest.NewRecorder()
	s.newPortal(s.config).ServeHTTP(res, req)
	if res.Code != http.StatusOK || strings.TrimSpace(res.Body.String()) != `{"url":"/"}` {
		t.Errorf("sign-out = %d %s", res.Code, res.Body)
	}
	if set := res.Header().Get("Set-Cookie"); !strings.HasPrefix(set, sessionCookie+"=;") || !strings.Contains(set, "Max-Age=0") {
		t.Errorf("Set-Cookie = %q", set)
	}
}

func TestUnsafeRequests(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		header map[string]string
		status int
	}{
		"cross-site":  {map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://attacker.example.test"}, http.StatusForbidden},
		"same-site":   {map[string]string{"Sec-Fetch-Site": "same-site", "Origin": "https://media.example.test"}, http.StatusForbidden},
		"old browser": {map[string]string{"Origin": "https://attacker.example.test"}, http.StatusForbidden},
		"same-origin": {map[string]string{"Sec-Fetch-Site": "same-origin"}, http.StatusOK},
		"form":        {map[string]string{"Sec-Fetch-Site": "same-origin", "Content-Type": "application/x-www-form-urlencoded"}, http.StatusUnsupportedMediaType},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newSite(t)
			s.signIn()
			header := map[string]string{"Content-Type": "application/json"}
			for name, value := range tt.header {
				header[name] = value
			}
			if res := s.send(http.MethodPost, "/auth/logout", "{}", header); res.status != tt.status {
				t.Errorf("status = %d, want %d", res.status, tt.status)
			}
			if signedOut := s.sessionCookie() == ""; signedOut != (tt.status == http.StatusOK) {
				t.Errorf("signed out = %v", signedOut)
			}
		})
	}
}

func TestUnknownPaths(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	for path, status := range map[string]int{
		"/api/nothing": http.StatusNotFound, "/auth/nothing": http.StatusNotFound, "/media": http.StatusOK,
	} {
		if res := s.get(path); res.status != status {
			t.Errorf("GET %s = %d, want %d", path, res.status, status)
		}
	}
}

func TestNewRefusesBadConfig(t *testing.T) {
	t.Parallel()
	for name, config := range map[string]portal.Config{
		"no keys":   {Origin: "https://portal.example.test"},
		"no origin": {SessionKeys: [][32]byte{{1}}},
	} {
		if _, err := portal.New(config, http.NotFoundHandler()); err == nil {
			t.Errorf("%s: New accepted it", name)
		}
	}
}
