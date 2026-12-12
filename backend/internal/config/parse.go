package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/mail"
	"net/netip"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

func parseText(value string) (string, error) { return value, nil }

// parseURL parses an absolute URL that holds nothing but a scheme, a host and
// a path. Its errors don't repeat the URL, which could hold credentials.
func parseURL(value string, schemes ...string) (*url.URL, error) {
	u, err := url.Parse(value)
	if err != nil {
		return nil, errors.New("is not a valid URL")
	}
	valid := false
	for _, scheme := range schemes {
		valid = valid || u.Scheme == scheme
	}
	switch {
	case !valid || u.Opaque != "":
		return nil, fmt.Errorf("must start with %s://", strings.Join(schemes, ":// or "))
	case u.Hostname() == "":
		return nil, errors.New("must name a host")
	case u.User != nil:
		return nil, errors.New("must not hold credentials")
	case strings.ContainsAny(value, "?#"):
		return nil, errors.New("must not have a query or fragment")
	case u.Port() != "" && !validPort(u.Port()):
		return nil, errors.New("has an invalid port")
	}
	return u, nil
}

func validPort(port string) bool {
	_, err := strconv.ParseUint(port, 10, 16)
	return err == nil && port[0] != '0'
}

var asciiHost = regexp.MustCompile(`^[a-z0-9._:-]+$`)

// parseOrigin returns the origin as browsers write it: lowercase, without the
// default port or a trailing slash.
func parseOrigin(value string) (string, error) {
	u, err := parseURL(value, "https")
	if err != nil {
		return "", err
	}
	host, port := strings.ToLower(u.Hostname()), u.Port()
	if u.Path != "" && u.Path != "/" {
		return "", errors.New("must not have a path")
	}
	if !asciiHost.MatchString(host) {
		return "", errors.New("must write its host in ASCII")
	}
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if port != "" && port != "443" {
		host += ":" + port
	}
	return "https://" + host, nil
}

// parseIssuer keeps the issuer exactly as written. It accepts http only on
// this machine, for development against a fake identity provider.
func parseIssuer(value string) (string, error) {
	u, err := parseURL(value, "https", "http")
	if err != nil {
		return "", err
	}
	if u.Scheme == "http" && !isLoopback(u.Hostname()) {
		return "", errors.New("must start with https://")
	}
	return value, nil
}

func isLoopback(host string) bool {
	ip, err := netip.ParseAddr(host)
	return host == "localhost" || err == nil && ip.IsLoopback()
}

// parseBaseURL returns the URL without a trailing slash, so that a path can be
// appended to it.
func parseBaseURL(value string) (string, error) {
	return baseURL(value, "https", "http")
}

func parseHTTPSURL(value string) (string, error) {
	return baseURL(value, "https")
}

func baseURL(value string, schemes ...string) (string, error) {
	u, err := parseURL(value, schemes...)
	if err != nil {
		return "", err
	}
	return u.Scheme + "://" + u.Host + strings.TrimRight(u.EscapedPath(), "/"), nil
}

func isHTTPS(valid string) bool { return strings.HasPrefix(valid, "https://") }

// originOf returns the scheme and host of a valid URL, or "" for "".
func originOf(valid string) string {
	u, err := url.Parse(valid)
	if err != nil || valid == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

func parseListen(value string) (string, error) {
	if _, port, err := net.SplitHostPort(value); err != nil || !validPort(port) {
		return "", errors.New("must be host:port or :port, with a port from 1 to 65535")
	}
	return value, nil
}

func parseSocket(path string) (Endpoint, error) {
	if !filepath.IsAbs(path) {
		return Endpoint{}, errors.New("must give the socket as an absolute path")
	}
	return Endpoint{Network: "unix", Address: path}, nil
}

func parseInternalListen(value string) (Endpoint, error) {
	if path, ok := strings.CutPrefix(value, "unix:"); ok {
		return parseSocket(path)
	}
	address, ok := strings.CutPrefix(value, "tcp:")
	if !ok {
		return Endpoint{}, errors.New("must be unix:/path or tcp:host:port")
	}
	address, err := parseListen(address)
	if err != nil {
		return Endpoint{}, err
	}
	return Endpoint{Network: "tcp", Address: address}, nil
}

func parseAdminURL(value string) (Endpoint, error) {
	if path, ok := strings.CutPrefix(value, "unix:"); ok {
		return parseSocket(path)
	}
	u, err := parseURL(value, "http")
	if err != nil || u.Port() == "" || u.Path != "" && u.Path != "/" {
		return Endpoint{}, errors.New("must be unix:/path or http://host:port")
	}
	return Endpoint{Network: "tcp", Address: u.Host}, nil
}

// shareAddress reports whether the two listeners could accept the same
// connection. On one port, only two different IP addresses are surely apart.
func shareAddress(ui string, internal Endpoint) bool {
	if internal.Network != "tcp" || ui == "" {
		return false
	}
	uiHost, uiPort, _ := net.SplitHostPort(ui)
	internalHost, internalPort, _ := net.SplitHostPort(internal.Address)
	a, errA := strconv.Atoi(uiPort)
	b, errB := strconv.Atoi(internalPort)
	if errA != nil || errB != nil || a != b {
		return false
	}
	uiIP, errA := netip.ParseAddr(uiHost)
	internalIP, errB := netip.ParseAddr(internalHost)
	apart := errA == nil && errB == nil && !uiIP.IsUnspecified() && !internalIP.IsUnspecified() &&
		uiIP.Unmap() != internalIP.Unmap()
	return !apart
}

func parseNetworks(value string) ([]netip.Prefix, error) {
	var networks []netip.Prefix
	for i, item := range strings.Split(value, ",") {
		item = strings.TrimSpace(item)
		network, err := netip.ParsePrefix(item)
		if ip, ipErr := netip.ParseAddr(item); ipErr == nil && ip.Zone() == "" {
			network, err = netip.PrefixFrom(ip, ip.BitLen()), nil
		}
		switch {
		case err != nil:
			return nil, fmt.Errorf("item %d is not a network such as 192.0.2.0/24, or an IP address", i+1)
		case network.Addr().Is4In6():
			return nil, fmt.Errorf("item %d must be written as an IPv4 network", i+1)
		case network != network.Masked():
			return nil, fmt.Errorf("item %d has address bits set beyond its prefix length", i+1)
		}
		networks = append(networks, network)
	}
	return networks, nil
}

// parseDuration parses a Go duration such as 90m, or a number of days: 7d.
func parseDuration(value string) (time.Duration, error) {
	const day = 24 * time.Hour
	duration, err := time.ParseDuration(value)
	if days, ok := strings.CutSuffix(value, "d"); ok {
		var n int64
		n, err = strconv.ParseInt(days, 10, 64)
		if n > math.MaxInt64/int64(day) {
			err = strconv.ErrRange
		}
		duration = time.Duration(n) * day
	}
	if err != nil || duration <= 0 {
		return 0, errors.New("must be a positive duration such as 7d, 12h or 30m")
	}
	return duration, nil
}

func parseSMTPURL(value string) (SMTP, error) {
	u, err := parseURL(value, "smtps", "smtp")
	if err != nil {
		return SMTP{}, err
	}
	if u.Path != "" && u.Path != "/" {
		return SMTP{}, errors.New("must not have a path")
	}
	implicit, port := u.Scheme == "smtps", u.Port()
	switch {
	case port != "":
	case implicit:
		port = "465"
	default:
		port = "587"
	}
	return SMTP{Address: net.JoinHostPort(u.Hostname(), port), ImplicitTLS: implicit}, nil
}

func parseMailbox(value string) (mail.Address, error) {
	address, err := mail.ParseAddress(value)
	if err != nil {
		return mail.Address{}, errors.New("must be an email address, such as Foyer <foyer@example.test>")
	}
	return *address, nil
}

// lines returns the lines of a secret file that aren't blank.
func lines(content string) ([]string, error) {
	var found []string
	for line := range strings.Lines(content) {
		if line = strings.TrimSpace(line); line != "" {
			found = append(found, line)
		}
	}
	if len(found) == 0 {
		return nil, errors.New("the file is empty")
	}
	return found, nil
}

// parseSecret reads a file that holds one secret, with or without a final
// newline.
func parseSecret(content string) (Secret[string], error) {
	if strings.TrimSpace(content) == "" {
		return Secret[string]{}, errors.New("the file is empty")
	}
	value := strings.TrimRight(content, "\r\n")
	if strings.ContainsFunc(value, isControl) {
		return Secret[string]{}, errors.New("the file must hold one line of text")
	}
	return NewSecret(value), nil
}

func isControl(r rune) bool { return r < ' ' || r == 0x7f }

func parseKeys(content string) ([]Key, error) {
	found, err := lines(content)
	if err != nil {
		return nil, err
	}
	var keys []Key
	for i, line := range found {
		decoded, err := base64.StdEncoding.Strict().DecodeString(line)
		if err != nil || len(decoded) != 32 {
			return nil, fmt.Errorf("key %d is not 32 bytes in base64", i+1)
		}
		keys = append(keys, NewSecret([32]byte(decoded)))
	}
	return keys, nil
}

// minToken is the shortest token accepted, in bytes.
const minToken = 32

func parseTokens(content string) ([]Secret[string], error) {
	found, err := lines(content)
	if err != nil {
		return nil, err
	}
	var tokens []Secret[string]
	for i, line := range found {
		if len(line) < minToken {
			return nil, fmt.Errorf("token %d is shorter than %d bytes", i+1, minToken)
		}
		if strings.ContainsFunc(line, func(r rune) bool { return r <= ' ' || r >= 0x7f }) {
			return nil, fmt.Errorf("token %d has characters that don't fit in an HTTP header", i+1)
		}
		tokens = append(tokens, NewSecret(line))
	}
	return tokens, nil
}

func parseToken(content string) (Secret[string], error) {
	tokens, err := parseTokens(content)
	if err != nil {
		return Secret[string]{}, err
	}
	if len(tokens) != 1 {
		return Secret[string]{}, errors.New("the file must hold one token")
	}
	return tokens[0], nil
}

// headerName is the token syntax of RFC 9110.
var headerName = regexp.MustCompile("^[!#$%&'*+.^_`|~0-9A-Za-z-]+$")

func parseHeaders(content string) (Secret[http.Header], error) {
	found, err := lines(content)
	if err != nil {
		return Secret[http.Header]{}, err
	}
	headers := make(http.Header)
	for i, line := range found {
		name, value, ok := strings.Cut(line, ":")
		value = strings.TrimSpace(value)
		if !ok || !headerName.MatchString(name) || value == "" || strings.ContainsFunc(value, isControl) {
			return Secret[http.Header]{}, fmt.Errorf("line %d is not a header written as Name: value", i+1)
		}
		headers.Add(name, value)
	}
	return NewSecret(headers), nil
}
