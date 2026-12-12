// Package mediaserver is Admin's client for the media server's admin API. It holds an admin credential, so the Portal must not import it.
package mediaserver

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	timeout = 10 * time.Second
	// Each account takes about 3 KB.
	maxAnswer = 16 << 20
)

// ErrAccountNotFound means that the media server has no account that certainly
// belongs to the Member.
var ErrAccountNotFound = errors.New("no unique media account with exactly this name")

// Client calls the media server with an API key. It is safe for concurrent use.
// It never puts the API key or a password in an error.
type Client struct {
	baseURL string
	apiKey  string
}

// NewClient returns a Client for the media server at baseURL, which has no
// trailing slash.
func NewClient(baseURL, apiKey string) *Client {
	return &Client{baseURL: baseURL, apiKey: apiKey}
}

// Account is a Member's account on the media server. Only FindAccount makes a
// usable one, so a password can't be set for an id from anywhere else.
type Account struct {
	id        string
	lastLogin *time.Time
}

// LastLogin returns when the account last signed in to the media server or to
// an app that signs in through it, or nil if it never did. An account that has
// signed in may already have a password that its owner uses.
func (a Account) LastLogin() *time.Time { return a.lastLogin }

// FindAccount returns the account whose name is exactly username. The error is
// ErrAccountNotFound if there is none or several, or if another account's name
// differs only in case, because the media server ignores case at sign-in.
func (c *Client) FindAccount(ctx context.Context, username string) (Account, error) {
	if username == "" {
		return Account{}, ErrAccountNotFound
	}
	answer, err := c.call(ctx, http.MethodGet, "/Users", nil, http.StatusOK)
	if err != nil {
		return Account{}, fmt.Errorf("list media accounts: %w", err)
	}
	var users []struct {
		ID   string `json:"Id"`
		Name string `json:"Name"`
		// The media server leaves it out for a user who never signed in.
		LastLoginDate *time.Time `json:"LastLoginDate"`
	}
	if err := json.Unmarshal(answer, &users); err != nil {
		return Account{}, errors.New("list media accounts: the answer isn't a list of accounts")
	}

	var found []Account
	exact := false
	for _, user := range users {
		if strings.EqualFold(user.Name, username) {
			found = append(found, Account{id: user.ID, lastLogin: user.LastLoginDate})
			exact = user.Name == username
		}
	}
	if len(found) != 1 || !exact {
		return Account{}, ErrAccountNotFound
	}
	if found[0].id == "" {
		return Account{}, errors.New("list media accounts: the account has no id")
	}
	return found[0], nil
}

// SetPassword sets the account's Media password, exactly as given, and ends all
// of its media server sessions. It doesn't check LastLogin or the password
// policy: the caller does both first. After an error the password may still
// have changed, for example if the answer was lost.
func (c *Client) SetPassword(ctx context.Context, account Account, password string) error {
	switch {
	case account.id == "":
		return errors.New("set media password: no account")
	case password == "":
		// The media server would remove the password and let anyone sign in.
		return errors.New("set media password: the password is empty")
	case !utf8.ValidString(password):
		return errors.New("set media password: the password is not valid UTF-8")
	}
	// Never add ResetPassword here: it removes the password.
	body, err := json.Marshal(struct{ NewPw string }{password})
	if err != nil {
		return fmt.Errorf("set media password: %w", err)
	}
	query := url.Values{"userId": {account.id}}
	_, err = c.call(ctx, http.MethodPost, "/Users/Password?"+query.Encode(), body, http.StatusNoContent)
	if err != nil {
		return fmt.Errorf("set media password: %w", err)
	}
	return nil
}

// call sends one request and returns the body of the answer, which must have
// wantStatus.
func (c *Client) call(ctx context.Context, method, path string, body []byte, wantStatus int) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", `MediaBrowser Token="`+c.apiKey+`"`)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	// Not an http.Client, because it follows redirects, and a 307 would send the
	// password on to another address.
	res, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		return nil, withoutAnswer(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != wantStatus {
		return nil, errors.New("unexpected status " + strconv.Itoa(res.StatusCode))
	}
	answer, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer+1))
	if err != nil {
		return nil, withoutAnswer(err)
	}
	if len(answer) > maxAnswer {
		return nil, errors.New("the answer is too long")
	}
	return answer, nil
}

// withoutAnswer returns err if it is about the connection. Any other error from
// net/http may quote the answer, in which a broken server could repeat the API
// key and the password.
func withoutAnswer(err error) error {
	_, isNetwork := errors.AsType[net.Error](err)
	_, isCertificate := errors.AsType[*tls.CertificateVerificationError](err)
	if isNetwork || isCertificate || errors.Is(err, context.Canceled) {
		return err
	}
	return errors.New("the answer is broken")
}
