// Package mediaserver is Admin's client for the media server's admin API
// (Jellyfin). It holds an admin credential, so the Portal must not import it.
package mediaserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	timeout = 10 * time.Second
	// A user takes about 3 KB.
	maxUsersAnswer = 16 << 20
)

// ErrAccountNotFound means that the media server has no account that certainly
// belongs to the Member.
var ErrAccountNotFound = errors.New("no unique media account with exactly this name")

// Client calls the media server with an API key. It is safe for concurrent use.
// Its errors never hold the API key or a password.
type Client struct {
	url    string
	apiKey string
	client *http.Client
}

// NewClient returns a Client for the media server at url, a base URL without a
// trailing slash.
func NewClient(url, apiKey string) *Client {
	return &Client{
		url:    url,
		apiKey: apiKey,
		client: &http.Client{
			Timeout: timeout,
			// A 307 or 308 would send the password on to another address.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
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
	res, err := c.do(ctx, http.MethodGet, "/Users", nil)
	if err != nil {
		return Account{}, fmt.Errorf("list media accounts: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return Account{}, errors.New("list media accounts: unexpected status " + strconv.Itoa(res.StatusCode))
	}
	var users []struct {
		ID   string `json:"Id"`
		Name string `json:"Name"`
		// The media server leaves it out for a user who never signed in.
		LastLoginDate *time.Time `json:"LastLoginDate"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxUsersAnswer)).Decode(&users); err != nil {
		return Account{}, fmt.Errorf("list media accounts: %w", err)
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
	res, err := c.do(ctx, http.MethodPost, "/Users/Password?"+query.Encode(), body)
	if err != nil {
		return fmt.Errorf("set media password: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusNoContent {
		return errors.New("set media password: unexpected status " + strconv.Itoa(res.StatusCode))
	}
	return nil
}

func (c *Client) do(ctx context.Context, method, path string, body []byte) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.url+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", `MediaBrowser Token="`+c.apiKey+`"`)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return c.client.Do(req)
}
