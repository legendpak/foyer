// Package configtest gives tests the example configuration in examples/.
package configtest

import (
	"bytes"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// secrets are the files that examples/*.env name below /etc/foyer/secrets.
var secrets = map[string]string{
	"portal-client-secret": "portal-client-secret\n",
	"admin-client-secret":  "admin-client-secret\n",
	"session-keys":         Key('a') + "\n" + Key('b') + "\n",
	"encryption-keys":      Key('c') + "\n",
	"portal-token":         strings.Repeat("t", 43) + "\n",
	"idp-api-key":          "idp-api-key\n",
	"media-api-key":        "media-api-key\n",
	"requests-api-key":     "requests-api-key\n",
	"smtp-password":        "smtp password\n",
	"status-headers":       "X-Client-Id: foyer\nX-Client-Secret: a: b\n",
}

// Key returns a valid key as a key file writes it: 32 times b, in base64.
func Key(b byte) string {
	return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{b}, 32))
}

// Example returns the variables in examples/<app>.env. The secret files they
// name are in a temporary directory, and the catalog is the one in examples/.
func Example(t testing.TB, app string) map[string]string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range secrets {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	examples := filepath.Join(Repository(t), "examples")
	content, err := os.ReadFile(filepath.Join(examples, app+".env")) //nolint:gosec // A file of this repository.
	if err != nil {
		t.Fatal(err)
	}
	env := make(map[string]string)
	for line := range strings.Lines(string(content)) {
		name, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok || strings.HasPrefix(name, "#") {
			continue
		}
		value = strings.Replace(value, "/etc/foyer/secrets", dir, 1)
		env[name] = strings.Replace(value, "/etc/foyer", examples, 1)
	}
	return env
}

// Repository returns the root directory of this repository.
func Repository(t testing.TB) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "examples", "catalog.yaml")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("the test doesn't run inside the repository")
		}
		dir = parent
	}
}

// Environ returns env in the form of os.Environ.
func Environ(env map[string]string) []string {
	list := []string{"PATH=/bin", "HOME=/"}
	for name, value := range env {
		list = append(list, name+"="+value)
	}
	return list
}
