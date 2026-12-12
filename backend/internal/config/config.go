// Package config reads each app's configuration from its FOYER_* environment
// variables and the files they name. Every check is local: nothing here
// contacts another system. docs/deployment.md describes the variables.
package config

import (
	"net/http"
	"net/mail"
	"net/netip"
	"strings"
	"time"

	"github.com/legendpak/foyer/backend/internal/catalog"
)

// Portal is the Portal's configuration.
type Portal struct {
	Origin      string // scheme and host, as browsers send it in an Origin header
	Listen      string // TCP address
	Catalog     *catalog.Catalog
	OIDC        OIDC
	SessionKeys []Key    // current key first, at least one
	Admin       Endpoint // Admin's internal listener
	AdminToken  Secret[string]
}

// Admin is Admin's configuration.
type Admin struct {
	Origin         string // as in Portal
	PortalOrigin   string
	UIListen       string // TCP address
	InternalListen Endpoint

	TrustedNetworks []netip.Prefix // at least one
	ProxyAddresses  []netip.Prefix // whose X-Forwarded-For is trusted; may be empty

	Catalog *catalog.Catalog
	DataDir string

	OIDC           OIDC
	PortalClientID string // the audience of the Member ID tokens the Portal sends
	AdminGroup     string

	EncryptionKeys []Key            // current key first, at least one
	PortalTokens   []Secret[string] // bearer tokens accepted from the Portal, at least one

	IdentityProvider     API
	Media                API
	MediaPublicURL       string  // where a Member's browser opens the media server
	Requests             *API    // the requests app; nil when not configured
	Status               *Status // nil when not configured
	SMTP                 *SMTP   // nil when not configured
	BreachedPasswordsURL string

	InviteLifetime time.Duration
	SessionIdle    time.Duration
	SessionMax     time.Duration
}

// OIDC is an app's client at the identity provider.
type OIDC struct {
	Issuer       string // exactly as configured, to compare with an ID token's iss
	ClientID     string
	ClientSecret Secret[string]
}

// API is another system's HTTP API and the key for it.
type API struct {
	URL string // without a trailing slash
	Key Secret[string]
}

// Status is the uptime checker.
type Status struct {
	URL     string              // without a trailing slash
	Headers Secret[http.Header] // sent with every request; may be empty
}

// SMTP is the relay that sends Admin's email. TLS is always required.
type SMTP struct {
	Address     string // host:port
	ImplicitTLS bool   // TLS from the first byte; otherwise STARTTLS is required
	Username    string
	Password    Secret[string]
	From        mail.Address
}

// Endpoint is the address of Admin's internal listener, in the form net.Listen
// and net.Dial take.
type Endpoint struct {
	Network string // "unix" or "tcp"
	Address string // an absolute socket path, or host:port
}

const (
	portalListen   = ":8080"
	adminUIListen  = ":8081"
	internalListen = "unix:/run/foyer/admin.sock"

	breachedPasswordsURL = "https://api.pwnedpasswords.com" //nolint:gosec // Not a password.

	inviteLifetime = "7d"
	sessionIdle    = "1h"
	sessionMax     = "12h"
)

// LoadPortal reads the Portal's configuration from environ, in the form of
// os.Environ. Its error lists every problem found and names the variable each
// one is in, without the variable's value.
func LoadPortal(environ []string) (Portal, error) {
	e := newEnv(environ)
	cfg := Portal{
		Origin:      required(e, "FOYER_ORIGIN", parseOrigin),
		Listen:      optional(e, "FOYER_LISTEN", portalListen, parseListen),
		Catalog:     required(e, "FOYER_CATALOG_FILE", catalog.Load),
		OIDC:        loadOIDC(e),
		SessionKeys: required(e, "FOYER_SESSION_KEYS_FILE", fromFile(parseKeys)),
		Admin:       required(e, "FOYER_ADMIN_URL", parseAdminURL),
		AdminToken:  required(e, "FOYER_ADMIN_TOKEN_FILE", fromFile(parseToken)),
	}
	if err := e.finish(); err != nil {
		return Portal{}, err
	}
	return cfg, nil
}

// LoadAdmin reads Admin's configuration as LoadPortal reads the Portal's.
func LoadAdmin(environ []string) (Admin, error) {
	e := newEnv(environ)
	cfg := Admin{
		Origin:               required(e, "FOYER_ORIGIN", parseOrigin),
		PortalOrigin:         required(e, "FOYER_PORTAL_ORIGIN", parseOrigin),
		UIListen:             optional(e, "FOYER_UI_LISTEN", adminUIListen, parseListen),
		InternalListen:       optional(e, "FOYER_INTERNAL_LISTEN", internalListen, parseInternalListen),
		TrustedNetworks:      required(e, "FOYER_TRUSTED_NETWORKS", parseNetworks),
		ProxyAddresses:       optional(e, "FOYER_PROXY_ADDRESSES", "", parseNetworks),
		Catalog:              required(e, "FOYER_CATALOG_FILE", catalog.Load),
		DataDir:              required(e, "FOYER_DATA_DIR", parseText),
		OIDC:                 loadOIDC(e),
		PortalClientID:       required(e, "FOYER_PORTAL_CLIENT_ID", parseText),
		AdminGroup:           required(e, "FOYER_ADMIN_GROUP", parseText),
		EncryptionKeys:       required(e, "FOYER_ENCRYPTION_KEYS_FILE", fromFile(parseKeys)),
		PortalTokens:         required(e, "FOYER_PORTAL_TOKENS_FILE", fromFile(parseTokens)),
		Media:                loadAPI(e, "FOYER_MEDIA_URL", "FOYER_MEDIA_API_KEY_FILE"),
		BreachedPasswordsURL: optional(e, "FOYER_BREACHED_PASSWORDS_URL", breachedPasswordsURL, parseBaseURL),
		InviteLifetime:       optional(e, "FOYER_INVITE_LIFETIME", inviteLifetime, parseDuration),
		SessionIdle:          optional(e, "FOYER_SESSION_IDLE", sessionIdle, parseDuration),
		SessionMax:           optional(e, "FOYER_SESSION_MAX", sessionMax, parseDuration),
	}
	cfg.IdentityProvider = API{
		URL: optional(e, "FOYER_IDP_API_URL", originOf(cfg.OIDC.Issuer), parseBaseURL),
		Key: required(e, "FOYER_IDP_API_KEY_FILE", fromFile(parseSecret)),
	}
	// Links need https. An http media URL is a private address that a Member's
	// browser can't use, so it can't stand in for the public one.
	if strings.HasPrefix(cfg.Media.URL, "http://") {
		cfg.MediaPublicURL = required(e, "FOYER_MEDIA_PUBLIC_URL", parseHTTPSURL)
	} else {
		cfg.MediaPublicURL = optional(e, "FOYER_MEDIA_PUBLIC_URL", cfg.Media.URL, parseHTTPSURL)
	}
	if e.anySet("FOYER_REQUESTS_URL", "FOYER_REQUESTS_API_KEY_FILE") {
		api := loadAPI(e, "FOYER_REQUESTS_URL", "FOYER_REQUESTS_API_KEY_FILE")
		cfg.Requests = &api
	}
	if e.anySet("FOYER_STATUS_URL", "FOYER_STATUS_HEADERS_FILE") {
		cfg.Status = &Status{
			URL:     required(e, "FOYER_STATUS_URL", parseBaseURL),
			Headers: optional(e, "FOYER_STATUS_HEADERS_FILE", "", fromFile(parseHeaders)),
		}
	}
	if e.anySet("FOYER_SMTP_URL", "FOYER_SMTP_USERNAME", "FOYER_SMTP_PASSWORD_FILE", "FOYER_SMTP_FROM") {
		smtp := required(e, "FOYER_SMTP_URL", parseSMTPURL)
		smtp.Username = required(e, "FOYER_SMTP_USERNAME", parseText)
		smtp.Password = required(e, "FOYER_SMTP_PASSWORD_FILE", fromFile(parseSecret))
		smtp.From = required(e, "FOYER_SMTP_FROM", parseMailbox)
		cfg.SMTP = &smtp
	}

	if cfg.Origin != "" && cfg.Origin == cfg.PortalOrigin {
		e.refuse("FOYER_PORTAL_ORIGIN", "must differ from FOYER_ORIGIN: Admin needs an origin of its own")
	}
	if shareAddress(cfg.UIListen, cfg.InternalListen) {
		e.refuse("FOYER_INTERNAL_LISTEN", "must not share an address with FOYER_UI_LISTEN")
	}
	if err := e.finish(); err != nil {
		return Admin{}, err
	}
	return cfg, nil
}

// PortalListen reads only the address the Portal listens on.
func PortalListen(environ []string) (string, error) {
	return loadListen(environ, "FOYER_LISTEN", portalListen)
}

// AdminUIListen reads only the address Admin's UI listens on.
func AdminUIListen(environ []string) (string, error) {
	return loadListen(environ, "FOYER_UI_LISTEN", adminUIListen)
}

func loadListen(environ []string, name, fallback string) (string, error) {
	e := newEnv(environ)
	listen := optional(e, name, fallback, parseListen)
	return listen, e.err()
}

func loadOIDC(e *env) OIDC {
	return OIDC{
		Issuer:       required(e, "FOYER_OIDC_ISSUER", parseIssuer),
		ClientID:     required(e, "FOYER_OIDC_CLIENT_ID", parseText),
		ClientSecret: required(e, "FOYER_OIDC_CLIENT_SECRET_FILE", fromFile(parseSecret)),
	}
}

func loadAPI(e *env, urlName, keyName string) API {
	return API{
		URL: required(e, urlName, parseBaseURL),
		Key: required(e, keyName, fromFile(parseSecret)),
	}
}
