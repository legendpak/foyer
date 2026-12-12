package signin

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

const (
	// refreshAfter is how long an app relies on an ID token. A change at the
	// identity provider reaches a session within it.
	refreshAfter = 15 * time.Minute

	refreshTimeout = 30 * time.Second
)

// refresh is one use of a refresh token, shared by every call with that token.
type refresh struct {
	done chan struct{} // closed once the fields below are set
	next Tokens
	err  error
}

// Refresh returns tokens as they are for 15 minutes after the identity provider
// issued them. After that it spends the refresh token and returns new ones: the
// identity provider checks again that the person may use the app, and the new
// ID token has their current claims.
//
// The identity provider accepts a refresh token once, so calls with the same
// tokens share the result. That includes calls that come up to 15 minutes
// later, from a request sent before the browser had the new session. It isn't
// longer, so that a copied session doesn't stay hidden from the identity
// provider, which ends a sign-in when a spent token comes back.
//
// After ErrUnavailable, or the error of ctx, try the same tokens again soon.
// They work unless the refresh token was spent but the answer was lost or
// couldn't be checked. After any other error the sign-in is over.
func (c *Client) Refresh(ctx context.Context, tokens Tokens) (Tokens, error) {
	if !c.due(tokens) {
		return tokens, nil
	}
	c.mu.Lock()
	for spent, r := range c.refreshes {
		if r.finished() && c.due(r.next) {
			delete(c.refreshes, spent)
		}
	}
	r, ok := c.refreshes[tokens.RefreshToken]
	if !ok {
		r = &refresh{done: make(chan struct{})}
		c.refreshes[tokens.RefreshToken] = r
		// Not tied to this call: if its request goes away, the token is spent
		// all the same.
		go c.run(context.WithoutCancel(ctx), r, tokens)
	}
	c.mu.Unlock()

	select {
	case <-r.done:
		return r.next, r.err
	case <-ctx.Done():
		return Tokens{}, ctx.Err()
	}
}

func (c *Client) due(tokens Tokens) bool {
	return c.config.Now().Sub(tokens.Issued) > refreshAfter
}

func (r *refresh) finished() bool {
	select {
	case <-r.done:
		return true
	default:
		return false
	}
}

func (c *Client) run(ctx context.Context, r *refresh, tokens Tokens) {
	ctx, cancel := context.WithTimeout(ctx, refreshTimeout)
	defer cancel()
	next, err := c.spend(ctx, tokens)

	c.mu.Lock()
	defer c.mu.Unlock()
	r.next, r.err = next, err
	if err != nil {
		delete(c.refreshes, tokens.RefreshToken)
	}
	close(r.done)
}

func (c *Client) spend(ctx context.Context, tokens Tokens) (Tokens, error) {
	p, err := c.discover(ctx)
	if err != nil {
		return Tokens{}, err
	}
	var old claims
	if err := old.read(tokens.IDToken); err != nil {
		return Tokens{}, err
	}
	ctx = oidc.ClientContext(ctx, c.http)
	// Checking the old token fetches the keys if they aren't known yet, even if
	// it has expired: the signature comes first. Without the keys the new tokens
	// would be lost after the refresh token is spent.
	if _, err := p.verifier.Verify(ctx, tokens.IDToken); keysUnavailable(err) {
		return Tokens{}, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	token, err := p.oauth.TokenSource(ctx, &oauth2.Token{RefreshToken: tokens.RefreshToken}).Token()
	if err != nil {
		return Tokens{}, tokenError(err)
	}
	next, idToken, err := c.check(ctx, p, token)
	if err != nil {
		return Tokens{}, err
	}
	if idToken.Subject != old.Sub {
		return Tokens{}, errors.New("the refreshed ID token is for another person")
	}
	if idToken.Nonce != "" && idToken.Nonce != old.Nonce {
		return Tokens{}, errors.New("the refreshed ID token is from another sign-in")
	}
	return next, nil
}
