package passwordpolicy

import (
	"context"
	"crypto/sha1" //nolint:gosec // The range API is defined on SHA-1.
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	breachedTimeout = 2500 * time.Millisecond
	// A padded answer has at most about 1,000 rows of 40 bytes.
	maxBreachedAnswer = 1 << 20

	// The API takes the first 5 hex digits of the hash and answers with the
	// other 35 of every hash that starts with them.
	hashPrefixLength = 5
)

// Checker applies the whole policy, with the breached-password check last. It
// is safe for concurrent use.
type Checker struct {
	breachedPasswordsURL string
	client               *http.Client
	logger               *slog.Logger
}

// NewChecker returns a Checker that looks passwords up at breachedPasswordsURL,
// the base URL of a Pwned Passwords range API without a trailing slash.
func NewChecker(breachedPasswordsURL string, logger *slog.Logger) *Checker {
	return &Checker{
		breachedPasswordsURL: breachedPasswordsURL,
		client: &http.Client{
			Timeout:       breachedTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		logger: logger,
	}
}

// Check runs CheckLocal's checks and then looks for the password in known
// breaches. Only the first 5 hex digits of its SHA-1 hash leave the process.
// If the lookup fails, Check logs that and accepts the password: the local
// checks are enough behind a throttled sign-in, and a third party's outage must
// not block Onboarding.
func (c *Checker) Check(ctx context.Context, password string, contextWords []string) Reason {
	if reason := CheckLocal(password, contextWords); reason != Accepted {
		return reason
	}
	breached, err := c.isBreached(ctx, password)
	if err != nil {
		c.logger.WarnContext(ctx, "breached-password check skipped", "error", err)
		return Accepted
	}
	if breached {
		return Breached
	}
	return Accepted
}

// isBreached never puts any part of the hash in its error, because the error is
// logged.
func (c *Checker) isBreached(ctx context.Context, password string) (bool, error) {
	sum := sha1.Sum([]byte(password)) //nolint:gosec // As above.
	hash := strings.ToUpper(hex.EncodeToString(sum[:]))
	prefix, suffix := hash[:hashPrefixLength], hash[hashPrefixLength:]

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.breachedPasswordsURL+"/range/"+prefix, nil)
	if err != nil {
		return false, withoutURL(err)
	}
	// Hides from an observer how many rows the prefix has.
	req.Header.Set("Add-Padding", "true")
	res, err := c.client.Do(req)
	if err != nil {
		return false, withoutURL(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return false, errors.New("unexpected status " + strconv.Itoa(res.StatusCode))
	}

	body, err := io.ReadAll(io.LimitReader(res.Body, maxBreachedAnswer+1))
	if err != nil {
		return false, fmt.Errorf("read the answer: %w", err)
	}
	if len(body) > maxBreachedAnswer {
		return false, errors.New("the answer is too long")
	}
	for row := range strings.SplitSeq(strings.TrimSpace(string(body)), "\n") {
		rowSuffix, rawCount, _ := strings.Cut(strings.TrimSpace(row), ":")
		count, err := strconv.Atoi(rawCount)
		if err != nil || len(rowSuffix) != len(suffix) {
			return false, errors.New("the answer isn't a list of hashes")
		}
		// Padding rows have a count of 0.
		if strings.EqualFold(rowSuffix, suffix) && count > 0 {
			return true, nil
		}
	}
	return false, nil
}

// withoutURL drops the URL that net/http puts in its errors.
func withoutURL(err error) error {
	if urlError, ok := errors.AsType[*url.Error](err); ok {
		return urlError.Err
	}
	return err
}
