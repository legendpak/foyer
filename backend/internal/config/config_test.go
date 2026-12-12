package config_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/legendpak/foyer/backend/internal/config"
	"github.com/legendpak/foyer/backend/internal/config/configtest"
)

// secret stands in for every secret in a refused configuration. No error may
// contain it. It is 32 characters, as long as a token has to be.
const secret = "not-for-the-log-0123456789abcdef"

func writeFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func reveal[T any](secrets []config.Secret[T]) []T {
	var values []T
	for _, s := range secrets {
		values = append(values, s.Reveal())
	}
	return values
}

func equal[T comparable](t *testing.T, field string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %v, want %v", field, got, want)
	}
}

func TestPortalExample(t *testing.T) {
	t.Parallel()
	env := configtest.Example(t, "portal")
	cfg, err := config.LoadPortal(configtest.Environ(env))
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "Origin", cfg.Origin, "https://portal.example.test")
	equal(t, "Listen", cfg.Listen, ":8080")
	equal(t, "services", len(cfg.Catalog.Services()), 2)
	equal(t, "OIDC.Issuer", cfg.OIDC.Issuer, "https://id.example.test")
	equal(t, "OIDC.ClientID", cfg.OIDC.ClientID, "foyer-portal")
	equal(t, "OIDC.ClientSecret", cfg.OIDC.ClientSecret.Reveal(), "portal-client-secret")
	equal(t, "SessionKeys", string(slices.Concat(sliceOf(cfg.SessionKeys)...)), strings.Repeat("a", 32)+strings.Repeat("b", 32))
	equal(t, "Admin", cfg.Admin, config.Endpoint{Network: "unix", Address: "/run/foyer/admin.sock"})
	equal(t, "AdminToken", cfg.AdminToken.Reveal(), strings.Repeat("t", 43))

	contract := []string{
		"FOYER_ORIGIN", "FOYER_LISTEN", "FOYER_CATALOG_FILE", "FOYER_OIDC_ISSUER", "FOYER_OIDC_CLIENT_ID",
		"FOYER_OIDC_CLIENT_SECRET_FILE", "FOYER_SESSION_KEYS_FILE", "FOYER_ADMIN_URL", "FOYER_ADMIN_TOKEN_FILE",
	}
	checkCoverage(t, env, contract)
}

func sliceOf(keys []config.Key) [][]byte {
	var values [][]byte
	for _, k := range reveal(keys) {
		values = append(values, k[:])
	}
	return values
}

func TestAdminExample(t *testing.T) {
	t.Parallel()
	env := configtest.Example(t, "admin")
	cfg, err := config.LoadAdmin(configtest.Environ(env))
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "Origin", cfg.Origin, "https://admin.example.test")
	equal(t, "PortalOrigin", cfg.PortalOrigin, "https://portal.example.test")
	equal(t, "UIListen", cfg.UIListen, ":8081")
	equal(t, "InternalListen", cfg.InternalListen, config.Endpoint{Network: "unix", Address: "/run/foyer/admin.sock"})
	if want := []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("2001:db8::/32")}; !slices.Equal(cfg.TrustedNetworks, want) {
		t.Errorf("TrustedNetworks = %v, want %v", cfg.TrustedNetworks, want)
	}
	if want := []netip.Prefix{netip.MustParsePrefix("198.51.100.7/32")}; !slices.Equal(cfg.ProxyAddresses, want) {
		t.Errorf("ProxyAddresses = %v, want %v", cfg.ProxyAddresses, want)
	}
	equal(t, "services", len(cfg.Catalog.Services()), 2)
	equal(t, "DataDir", cfg.DataDir, "/var/lib/foyer")
	equal(t, "OIDC.ClientID", cfg.OIDC.ClientID, "foyer-admin")
	equal(t, "OIDC.ClientSecret", cfg.OIDC.ClientSecret.Reveal(), "admin-client-secret")
	equal(t, "PortalClientID", cfg.PortalClientID, "foyer-portal")
	equal(t, "AdminGroup", cfg.AdminGroup, "admin")
	equal(t, "EncryptionKeys", string(slices.Concat(sliceOf(cfg.EncryptionKeys)...)), strings.Repeat("c", 32))
	equal(t, "PortalTokens", strings.Join(reveal(cfg.PortalTokens), ","), strings.Repeat("t", 43))
	equal(t, "IdentityProvider.URL", cfg.IdentityProvider.URL, "https://id.example.test")
	equal(t, "IdentityProvider.Key", cfg.IdentityProvider.Key.Reveal(), "idp-api-key")
	equal(t, "Media.URL", cfg.Media.URL, "http://media.internal.example.test:8096")
	equal(t, "Media.Key", cfg.Media.Key.Reveal(), "media-api-key")
	equal(t, "MediaPublicURL", cfg.MediaPublicURL, "https://media.example.test")
	equal(t, "Requests.URL", cfg.Requests.URL, "https://requests.example.test")
	equal(t, "Requests.Key", cfg.Requests.Key.Reveal(), "requests-api-key")
	equal(t, "Status.URL", cfg.Status.URL, "https://status.example.test")
	headers := cfg.Status.Headers.Reveal()
	equal(t, "Status.Headers", headers.Get("X-Client-Id")+"|"+headers.Get("X-Client-Secret"), "foyer|a: b")
	equal(t, "SMTP.Address", cfg.SMTP.Address, "smtp.example.test:587")
	equal(t, "SMTP.ImplicitTLS", cfg.SMTP.ImplicitTLS, false)
	equal(t, "SMTP.Username", cfg.SMTP.Username, "foyer")
	equal(t, "SMTP.Password", cfg.SMTP.Password.Reveal(), "smtp password")
	equal(t, "SMTP.From", cfg.SMTP.From.Address, "foyer@example.test")
	equal(t, "BreachedPasswordsURL", cfg.BreachedPasswordsURL, "https://breached.example.test")
	equal(t, "InviteLifetime", cfg.InviteLifetime, 7*24*time.Hour)
	equal(t, "SessionIdle", cfg.SessionIdle, time.Hour)
	equal(t, "SessionMax", cfg.SessionMax, 12*time.Hour)

	contract := []string{
		"FOYER_ORIGIN", "FOYER_PORTAL_ORIGIN", "FOYER_UI_LISTEN", "FOYER_INTERNAL_LISTEN", "FOYER_TRUSTED_NETWORKS",
		"FOYER_PROXY_ADDRESSES", "FOYER_CATALOG_FILE", "FOYER_DATA_DIR", "FOYER_OIDC_ISSUER", "FOYER_OIDC_CLIENT_ID",
		"FOYER_OIDC_CLIENT_SECRET_FILE", "FOYER_PORTAL_CLIENT_ID", "FOYER_ADMIN_GROUP", "FOYER_ENCRYPTION_KEYS_FILE",
		"FOYER_PORTAL_TOKENS_FILE", "FOYER_IDP_API_URL", "FOYER_IDP_API_KEY_FILE", "FOYER_MEDIA_URL",
		"FOYER_MEDIA_API_KEY_FILE", "FOYER_STATUS_URL", "FOYER_STATUS_HEADERS_FILE", "FOYER_SMTP_URL",
		"FOYER_SMTP_USERNAME", "FOYER_SMTP_FROM", "FOYER_SMTP_PASSWORD_FILE", "FOYER_BREACHED_PASSWORDS_URL",
		"FOYER_INVITE_LIFETIME", "FOYER_SESSION_IDLE", "FOYER_SESSION_MAX",
		"FOYER_MEDIA_PUBLIC_URL", "FOYER_REQUESTS_URL", "FOYER_REQUESTS_API_KEY_FILE",
	}
	checkCoverage(t, env, contract)
}

// checkCoverage checks that the example sets every variable of the contract and
// the documentation describes it. Loading the example has already shown that
// the app knows each one, because it refuses the others.
func checkCoverage(t *testing.T, env map[string]string, contract []string) {
	t.Helper()
	docs, err := os.ReadFile(filepath.Join(configtest.Repository(t), "docs", "deployment.md"))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := slices.Sorted(maps.Keys(env)), slices.Sorted(slices.Values(contract)); !slices.Equal(got, want) {
		t.Errorf("the example sets %q, want %q", got, want)
	}
	for _, name := range contract {
		if !bytes.Contains(docs, []byte("| `"+name+"` |")) {
			t.Errorf("docs/deployment.md has no row for %s", name)
		}
	}
}

func TestDefaults(t *testing.T) {
	t.Parallel()
	portal := configtest.Example(t, "portal")
	delete(portal, "FOYER_LISTEN")
	p, err := config.LoadPortal(configtest.Environ(portal))
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "Listen", p.Listen, ":8080")

	admin := configtest.Example(t, "admin")
	for _, name := range []string{
		"FOYER_UI_LISTEN", "FOYER_INTERNAL_LISTEN", "FOYER_PROXY_ADDRESSES", "FOYER_IDP_API_URL",
		"FOYER_REQUESTS_URL", "FOYER_REQUESTS_API_KEY_FILE", "FOYER_STATUS_URL", "FOYER_STATUS_HEADERS_FILE",
		"FOYER_SMTP_URL", "FOYER_SMTP_USERNAME", "FOYER_SMTP_FROM", "FOYER_SMTP_PASSWORD_FILE",
		"FOYER_BREACHED_PASSWORDS_URL", "FOYER_INVITE_LIFETIME", "FOYER_SESSION_IDLE", "FOYER_SESSION_MAX",
	} {
		delete(admin, name)
	}
	admin["FOYER_OIDC_ISSUER"] = "https://id.example.test/realms/foyer/"
	a, err := config.LoadAdmin(configtest.Environ(admin))
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "UIListen", a.UIListen, ":8081")
	equal(t, "InternalListen", a.InternalListen, config.Endpoint{Network: "unix", Address: "/run/foyer/admin.sock"})
	equal(t, "ProxyAddresses", len(a.ProxyAddresses), 0)
	equal(t, "OIDC.Issuer", a.OIDC.Issuer, "https://id.example.test/realms/foyer/")
	equal(t, "IdentityProvider.URL", a.IdentityProvider.URL, "https://id.example.test")
	equal(t, "Requests", a.Requests, nil)
	equal(t, "Status", a.Status, nil)
	equal(t, "SMTP", a.SMTP, nil)
	equal(t, "BreachedPasswordsURL", a.BreachedPasswordsURL, "https://api.pwnedpasswords.com")
	equal(t, "InviteLifetime", a.InviteLifetime, 7*24*time.Hour)
	equal(t, "SessionIdle", a.SessionIdle, time.Hour)
	equal(t, "SessionMax", a.SessionMax, 12*time.Hour)
}

// A variable set to nothing counts as unset, as compose files often leave it.
func TestEmptyOptionalVariableIsUnset(t *testing.T) {
	t.Parallel()
	env := configtest.Example(t, "portal")
	env["FOYER_LISTEN"] = ""
	cfg, err := config.LoadPortal(configtest.Environ(env))
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "Listen", cfg.Listen, ":8080")
}

func TestAcceptedForms(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, value string
		got         func(config.Admin) any
		want        any
	}{
		{"FOYER_ORIGIN", "https://Admin.Example.Test:443/", func(a config.Admin) any { return a.Origin }, "https://admin.example.test"},
		{"FOYER_ORIGIN", "https://admin.example.test:8443", func(a config.Admin) any { return a.Origin }, "https://admin.example.test:8443"},
		{"FOYER_INTERNAL_LISTEN", "tcp:192.0.2.1:8082", func(a config.Admin) any { return a.InternalListen }, config.Endpoint{Network: "tcp", Address: "192.0.2.1:8082"}},
		{"FOYER_PROXY_ADDRESSES", "198.51.100.7, 2001:db8::1", func(a config.Admin) any { return fmt.Sprint(a.ProxyAddresses) }, "[198.51.100.7/32 2001:db8::1/128]"},
		{"FOYER_MEDIA_URL", "https://media.example.test/base/", func(a config.Admin) any { return a.Media.URL }, "https://media.example.test/base"},
		{"FOYER_SMTP_URL", "smtps://smtp.example.test", func(a config.Admin) any { return a.SMTP.Address }, "smtp.example.test:465"},
		{"FOYER_SMTP_URL", "smtps://smtp.example.test:2465", func(a config.Admin) any { return a.SMTP.ImplicitTLS }, true},
		{"FOYER_SMTP_URL", "smtp://smtp.example.test", func(a config.Admin) any { return a.SMTP.Address }, "smtp.example.test:587"},
		{"FOYER_SMTP_FROM", "Foyer <foyer@example.test>", func(a config.Admin) any { return a.SMTP.From.Name }, "Foyer"},
		{"FOYER_SESSION_IDLE", "90m", func(a config.Admin) any { return a.SessionIdle }, 90 * time.Minute},
		{"FOYER_OIDC_ISSUER", "http://127.0.0.1:9000", func(a config.Admin) any { return a.OIDC.Issuer }, "http://127.0.0.1:9000"},
	}
	for _, tt := range tests {
		t.Run(tt.name+" "+tt.value, func(t *testing.T) {
			t.Parallel()
			env := configtest.Example(t, "admin")
			env[tt.name] = tt.value
			cfg, err := config.LoadAdmin(configtest.Environ(env))
			if err != nil {
				t.Fatal(err)
			}
			equal(t, tt.name, tt.got(cfg), tt.want)
		})
	}
}

func TestMediaPublicURLDefaultsToAnHTTPSMediaURL(t *testing.T) {
	t.Parallel()
	env := configtest.Example(t, "admin")
	delete(env, "FOYER_MEDIA_PUBLIC_URL")
	env["FOYER_MEDIA_URL"] = "https://media.example.test"
	cfg, err := config.LoadAdmin(configtest.Environ(env))
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "MediaPublicURL", cfg.MediaPublicURL, "https://media.example.test")
}

// refusal is one change to an example that must stop the app from starting.
type refusal struct {
	name     string
	variable string // must be in the error
	value    string // set when not empty; otherwise the variable is removed
	file     string // when not empty, the variable names a file with this content
	also     map[string]string
}

func (r refusal) check(t *testing.T, env map[string]string, load func([]string) error) {
	t.Helper()
	switch {
	case r.file != "":
		env[r.variable] = writeFile(t, r.file)
	case r.value != "":
		env[r.variable] = r.value
	default:
		delete(env, r.variable)
	}
	maps.Copy(env, r.also)
	err := load(configtest.Environ(env))
	if err == nil {
		t.Fatal("the app would start")
	}
	if !strings.Contains(err.Error(), r.variable+":") {
		t.Errorf("error = %q, want it to name %s", err, r.variable)
	}
	if strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), "hunter2") {
		t.Errorf("error = %q prints a secret", err)
	}
}

func TestPortalRefuses(t *testing.T) {
	t.Parallel()
	refusals := []refusal{
		{name: "unknown variable", variable: "FOYER_LISTEN_ADDRESS", value: ":8080"},
		{name: "another app's variable", variable: "FOYER_UI_LISTEN", value: ":8081"},
		{name: "secret passed as a value", variable: "FOYER_ADMIN_TOKEN", value: secret},
		{name: "secret passed as a path", variable: "FOYER_ADMIN_TOKEN_FILE", value: secret},
		{name: "port missing", variable: "FOYER_LISTEN", value: "8080"},
		{name: "port out of range", variable: "FOYER_LISTEN", value: ":80800"},
		{name: "port zero", variable: "FOYER_LISTEN", value: ":0"},
		{name: "Admin URL without a port", variable: "FOYER_ADMIN_URL", value: "http://admin.example.test"},
		{name: "Admin URL with a path", variable: "FOYER_ADMIN_URL", value: "http://admin.example.test:8082/internal"},
		{name: "Admin URL of another scheme", variable: "FOYER_ADMIN_URL", value: "https://admin.example.test:8082"},
		{name: "relative socket path", variable: "FOYER_ADMIN_URL", value: "unix:admin.sock"},
		{name: "short session key", variable: "FOYER_SESSION_KEYS_FILE", file: base64.StdEncoding.EncodeToString([]byte("short"))},
		{name: "short token", variable: "FOYER_ADMIN_TOKEN_FILE", file: secret[:31]},
		{name: "blank client secret", variable: "FOYER_OIDC_CLIENT_SECRET_FILE", file: "\n"},
		{name: "several tokens", variable: "FOYER_ADMIN_TOKEN_FILE", file: secret + "\n" + secret + "x\n"},
		{name: "catalog not there", variable: "FOYER_CATALOG_FILE", value: "/no/such/catalog.yaml"},
		{name: "secret passed as the catalog path", variable: "FOYER_CATALOG_FILE", value: "/no/such/" + secret},
		{name: "secret file passed as the catalog", variable: "FOYER_CATALOG_FILE", file: "hunter2\n"},
		{name: "secret file that looks like a YAML alias", variable: "FOYER_CATALOG_FILE", file: "*hunter2\n"},
		{name: "header file passed as the catalog", variable: "FOYER_CATALOG_FILE", file: "X-Client-Secret: " + secret + "\n"},
		{name: "invalid catalog", variable: "FOYER_CATALOG_FILE", file: "services: [{id: media}]"},
	}
	for _, name := range []string{
		"FOYER_ORIGIN", "FOYER_CATALOG_FILE", "FOYER_OIDC_ISSUER", "FOYER_OIDC_CLIENT_ID",
		"FOYER_OIDC_CLIENT_SECRET_FILE", "FOYER_SESSION_KEYS_FILE", "FOYER_ADMIN_URL", "FOYER_ADMIN_TOKEN_FILE",
	} {
		refusals = append(refusals, refusal{name: "missing " + name, variable: name})
	}
	for _, r := range refusals {
		t.Run(r.name, func(t *testing.T) {
			t.Parallel()
			r.check(t, configtest.Example(t, "portal"), func(env []string) error {
				_, err := config.LoadPortal(env)
				return err
			})
		})
	}
}

func TestAdminRefuses(t *testing.T) {
	t.Parallel()
	refusals := []refusal{
		{name: "unknown variable", variable: "FOYER_TRUSTED_NETWORK", value: "192.0.2.0/24"},
		{name: "secret passed as a value", variable: "FOYER_SMTP_PASSWORD", value: secret},

		{name: "http origin", variable: "FOYER_ORIGIN", value: "http://admin.example.test"},
		{name: "http Portal origin", variable: "FOYER_PORTAL_ORIGIN", value: "http://portal.example.test"},
		{name: "origin without a scheme", variable: "FOYER_ORIGIN", value: "admin.example.test"},
		{name: "origin without a host", variable: "FOYER_ORIGIN", value: "https://:443"},
		{name: "origin with a padded port", variable: "FOYER_ORIGIN", value: "https://admin.example.test:0443"},
		{name: "origin with a path", variable: "FOYER_ORIGIN", value: "https://example.test/admin"},
		{name: "origin with a query", variable: "FOYER_ORIGIN", value: "https://admin.example.test?a=b"},
		{name: "origin with credentials", variable: "FOYER_ORIGIN", value: "https://foyer:" + secret + "@admin.example.test"},
		{name: "origin that doesn't parse", variable: "FOYER_ORIGIN", value: "https://foyer:" + secret + "@admin example test"},
		{name: "one origin for both apps", variable: "FOYER_PORTAL_ORIGIN", value: "https://admin.example.test"},

		{name: "http issuer", variable: "FOYER_OIDC_ISSUER", value: "http://id.example.test"},
		{name: "issuer with a query", variable: "FOYER_OIDC_ISSUER", value: "https://id.example.test?a=b"},

		{name: "blank trusted networks", variable: "FOYER_TRUSTED_NETWORKS", value: " "},
		{name: "only a comma in trusted networks", variable: "FOYER_TRUSTED_NETWORKS", value: ","},
		{name: "trusted network that isn't one", variable: "FOYER_TRUSTED_NETWORKS", value: "192.0.2.0/24,lan"},
		{name: "trusted network with host bits", variable: "FOYER_TRUSTED_NETWORKS", value: "192.0.2.7/24"},
		{name: "IPv4-mapped network", variable: "FOYER_TRUSTED_NETWORKS", value: "::ffff:192.0.2.0/120"},
		{name: "proxy that isn't an address", variable: "FOYER_PROXY_ADDRESSES", value: "proxy.example.test"},

		{name: "internal listener without a kind", variable: "FOYER_INTERNAL_LISTEN", value: ":8082"},
		{name: "internal listener on the UI address", variable: "FOYER_INTERNAL_LISTEN", value: "tcp::8081"},
		{name: "internal listener inside a wildcard UI address", variable: "FOYER_INTERNAL_LISTEN", value: "tcp:127.0.0.1:8081"},
		{
			name: "wildcard internal listener over the UI address", variable: "FOYER_INTERNAL_LISTEN", value: "tcp:[::]:8081",
			also: map[string]string{"FOYER_UI_LISTEN": "127.0.0.1:8081"},
		},
		{
			name: "IPv4-mapped wildcard UI address", variable: "FOYER_INTERNAL_LISTEN", value: "tcp:127.0.0.1:8081",
			also: map[string]string{"FOYER_UI_LISTEN": "[::ffff:0.0.0.0]:8081"},
		},
		{
			name: "one address with and without a zone", variable: "FOYER_INTERNAL_LISTEN", value: "tcp:[::1]:8081",
			also: map[string]string{"FOYER_UI_LISTEN": "[::1%lo]:8081"},
		},
		{
			name: "listeners that may be one address by name", variable: "FOYER_INTERNAL_LISTEN", value: "tcp:localhost:8081",
			also: map[string]string{"FOYER_UI_LISTEN": "127.0.0.1:8081"},
		},

		{name: "media URL that isn't http", variable: "FOYER_MEDIA_URL", value: "ftp://media.example.test"},
		{name: "media URL with credentials", variable: "FOYER_MEDIA_URL", value: "https://foyer:" + secret + "@media.example.test"},
		{name: "http public media URL", variable: "FOYER_MEDIA_PUBLIC_URL", value: "http://media.example.test"},
		{name: "no public media URL for an http media URL", variable: "FOYER_MEDIA_PUBLIC_URL"},
		{name: "requests app without its key", variable: "FOYER_REQUESTS_API_KEY_FILE"},
		{name: "requests app key without its URL", variable: "FOYER_REQUESTS_URL"},
		{name: "status headers without a URL", variable: "FOYER_STATUS_URL"},

		{name: "SMTP without a URL", variable: "FOYER_SMTP_URL"},
		{name: "SMTP without a username", variable: "FOYER_SMTP_USERNAME"},
		{name: "SMTP without a password", variable: "FOYER_SMTP_PASSWORD_FILE"},
		{name: "SMTP without a sender", variable: "FOYER_SMTP_FROM"},
		{name: "sender that isn't an address", variable: "FOYER_SMTP_FROM", value: "Foyer"},
		{name: "SMTP of another scheme", variable: "FOYER_SMTP_URL", value: "plain://smtp.example.test:25"},
		{name: "SMTP asked to skip TLS", variable: "FOYER_SMTP_URL", value: "smtp://smtp.example.test?tls=off"},
		{name: "SMTP URL with credentials", variable: "FOYER_SMTP_URL", value: "smtps://foyer:" + secret + "@smtp.example.test"},

		{name: "duration without a unit", variable: "FOYER_INVITE_LIFETIME", value: "7"},
		{name: "zero duration", variable: "FOYER_SESSION_IDLE", value: "0s"},
		{name: "negative duration", variable: "FOYER_SESSION_MAX", value: "-1h"},
		{name: "duration too long to hold", variable: "FOYER_INVITE_LIFETIME", value: "99999999d"},

		{name: "secret file not there", variable: "FOYER_IDP_API_KEY_FILE", value: "/no/such/" + secret},
		{name: "secret file is a directory", variable: "FOYER_IDP_API_KEY_FILE", value: "/"},
		{name: "blank secret file", variable: "FOYER_MEDIA_API_KEY_FILE", file: " \n"},
		{name: "secret of several lines", variable: "FOYER_OIDC_CLIENT_SECRET_FILE", file: secret + "\nsecond\n"},
		{name: "key that isn't base64", variable: "FOYER_ENCRYPTION_KEYS_FILE", file: secret + "\n"},
		{name: "short key", variable: "FOYER_ENCRYPTION_KEYS_FILE", file: base64.StdEncoding.EncodeToString([]byte("short")) + "\n"},
		{name: "bad previous key", variable: "FOYER_ENCRYPTION_KEYS_FILE", file: configtest.Key('c') + "\n" + secret + "\n"},
		{name: "empty key list", variable: "FOYER_ENCRYPTION_KEYS_FILE", file: "\n\n"},
		{name: "short token", variable: "FOYER_PORTAL_TOKENS_FILE", file: secret + "\n" + secret[:31] + "\n"},
		{name: "token with a space", variable: "FOYER_PORTAL_TOKENS_FILE", file: secret + " " + secret + "\n"},
		{name: "empty token list", variable: "FOYER_PORTAL_TOKENS_FILE", file: "\n"},
		{name: "header without a value", variable: "FOYER_STATUS_HEADERS_FILE", file: "X-Client-Id: foyer\n" + secret + "\n"},
		{name: "header name with a space", variable: "FOYER_STATUS_HEADERS_FILE", file: "X Client: " + secret + "\n"},
		{name: "empty headers file", variable: "FOYER_STATUS_HEADERS_FILE", file: "\n"},
	}
	for _, name := range []string{
		"FOYER_ORIGIN", "FOYER_PORTAL_ORIGIN", "FOYER_TRUSTED_NETWORKS", "FOYER_CATALOG_FILE", "FOYER_DATA_DIR",
		"FOYER_OIDC_ISSUER", "FOYER_OIDC_CLIENT_ID", "FOYER_OIDC_CLIENT_SECRET_FILE", "FOYER_PORTAL_CLIENT_ID",
		"FOYER_ADMIN_GROUP", "FOYER_ENCRYPTION_KEYS_FILE", "FOYER_PORTAL_TOKENS_FILE", "FOYER_IDP_API_KEY_FILE",
		"FOYER_MEDIA_URL", "FOYER_MEDIA_API_KEY_FILE",
	} {
		refusals = append(refusals, refusal{name: "missing " + name, variable: name})
	}
	for _, r := range refusals {
		t.Run(r.name, func(t *testing.T) {
			t.Parallel()
			r.check(t, configtest.Example(t, "admin"), func(env []string) error {
				_, err := config.LoadAdmin(env)
				return err
			})
		})
	}
}

func TestEveryProblemIsReported(t *testing.T) {
	t.Parallel()
	_, err := config.LoadPortal([]string{"FOYER_TYPO=1", "FOYER_ORIGIN=http://portal.example.test"})
	if err == nil {
		t.Fatal("the app would start")
	}
	for _, want := range []string{"FOYER_TYPO:", "FOYER_ORIGIN:", "FOYER_ADMIN_URL:", "FOYER_CATALOG_FILE:"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q, want it to name %s", err, want)
		}
	}
}

func TestABadMediaURLIsOneProblem(t *testing.T) {
	t.Parallel()
	env := configtest.Example(t, "admin")
	delete(env, "FOYER_MEDIA_URL")
	delete(env, "FOYER_MEDIA_PUBLIC_URL")
	if _, err := config.LoadAdmin(configtest.Environ(env)); err == nil || err.Error() != "FOYER_MEDIA_URL: is required" {
		t.Errorf("error = %v, want only the one about FOYER_MEDIA_URL", err)
	}
}

func TestSeparateListenersOnOnePort(t *testing.T) {
	t.Parallel()
	env := configtest.Example(t, "admin")
	env["FOYER_UI_LISTEN"] = "192.0.2.1:8081"
	env["FOYER_INTERNAL_LISTEN"] = "tcp:192.0.2.2:8081"
	if _, err := config.LoadAdmin(configtest.Environ(env)); err != nil {
		t.Error(err)
	}
}

func TestSecretsAreNeverPrinted(t *testing.T) {
	t.Parallel()
	env := configtest.Example(t, "admin")
	env["FOYER_OIDC_CLIENT_SECRET_FILE"] = writeFile(t, secret)
	env["FOYER_PORTAL_TOKENS_FILE"] = writeFile(t, secret)
	env["FOYER_ENCRYPTION_KEYS_FILE"] = writeFile(t, base64.StdEncoding.EncodeToString([]byte(secret)))
	env["FOYER_STATUS_HEADERS_FILE"] = writeFile(t, "X-Key: "+secret)
	cfg, err := config.LoadAdmin(configtest.Environ(env))
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	slog.New(slog.NewTextHandler(&log, nil)).Info("config", "cfg", cfg, "key", cfg.EncryptionKeys[0], "secret", cfg.OIDC.ClientSecret)
	slog.New(slog.NewJSONHandler(&log, nil)).Info("config", "cfg", cfg, "key", cfg.EncryptionKeys[0], "secret", cfg.OIDC.ClientSecret)
	printed := log.String() + string(encoded)
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%d"} {
		unexported := struct{ key config.Key }{cfg.EncryptionKeys[0]}
		printed += fmt.Sprintf(verb, cfg) + fmt.Sprintf(verb, *cfg.Status) + fmt.Sprintf(verb, cfg.EncryptionKeys) +
			fmt.Sprintf(verb, unexported)
	}
	for _, form := range []string{
		secret, fmt.Sprintf("%x", secret), base64.StdEncoding.EncodeToString([]byte(secret)),
		strings.Trim(fmt.Sprintf("%d", []byte(secret)), "[]"),
	} {
		if strings.Contains(printed, form) {
			t.Errorf("printing the configuration shows a secret as %q", form)
		}
	}
}

// The healthcheck subcommand needs only the address, not a full configuration.
func TestListenAddressAlone(t *testing.T) {
	t.Parallel()
	for _, app := range []struct {
		variable, want string
		listen         func([]string) (string, error)
	}{
		{"FOYER_LISTEN", ":8080", config.PortalListen},
		{"FOYER_UI_LISTEN", ":8081", config.AdminUIListen},
	} {
		got, err := app.listen(nil)
		if err != nil || got != app.want {
			t.Errorf("default %s = %q, %v, want %q", app.variable, got, err, app.want)
		}
		got, err = app.listen([]string{app.variable + "=127.0.0.1:9000", "FOYER_ANYTHING=1"})
		if err != nil || got != "127.0.0.1:9000" {
			t.Errorf("%s = %q, %v", app.variable, got, err)
		}
		if _, err = app.listen([]string{app.variable + "=9000"}); err == nil || !strings.Contains(err.Error(), app.variable) {
			t.Errorf("bad %s: error = %v", app.variable, err)
		}
	}
}
