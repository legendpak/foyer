package fakes

import (
	"crypto/sha1" //nolint:gosec // The range API is defined on SHA-1.
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// BreachedPasswords is a fake of the breached-password range API.
type BreachedPasswords struct {
	recorder
}

// NewBreachedPasswords starts a fake that knows each password in counts and how
// often it was breached. A count of 0 is a padding row, as the real API sends.
func NewBreachedPasswords(t testing.TB, counts map[string]int) *BreachedPasswords {
	t.Helper()
	ranges := make(map[string][]string)
	for password, count := range counts {
		sum := sha1.Sum([]byte(password)) //nolint:gosec // As above.
		hash := strings.ToUpper(hex.EncodeToString(sum[:]))
		ranges[hash[:5]] = append(ranges[hash[:5]], fmt.Sprintf("%s:%d", hash[5:], count))
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /range/{prefix}", func(w http.ResponseWriter, req *http.Request) {
		prefix := req.PathValue("prefix")
		if _, err := hex.DecodeString(prefix + "0"); err != nil || len(prefix) != 5 {
			http.Error(w, "The hash prefix was not in a valid format", http.StatusBadRequest)
			return
		}
		rows := []string{
			"0018A45C4D1DEF81644B54AB7F969B88D65:13",
			"00D4F6E8FA6EECAD2A3AA415EEC418D38EC:0",
		}
		rows = append(rows, ranges[strings.ToUpper(prefix)]...)
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte(strings.Join(rows, "\r\n")))
	})
	f := new(BreachedPasswords)
	f.start(t, mux)
	return f
}
