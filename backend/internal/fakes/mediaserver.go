package fakes

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"
	"time"
)

// MediaServerAPIKey is the only API key that MediaServer accepts.
const MediaServerAPIKey = "media-server-api-key"

// MediaUser is a user of the fake media server.
type MediaUser struct {
	ID            string
	Name          string
	LastLoginDate *time.Time // nil if they never signed in
	Password      string     // empty if signing in needs none
}

// MediaServer is a fake of the media server's admin API, with the behaviour of
// Jellyfin 12.4 that Foyer relies on or must avoid.
type MediaServer struct {
	recorder
	users []MediaUser // guarded by recorder.mu
}

// NewMediaServer starts a fake that has users.
func NewMediaServer(t testing.TB, users ...MediaUser) *MediaServer {
	t.Helper()
	f := &MediaServer{users: slices.Clone(users)}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /Users", f.listUsers)
	mux.HandleFunc("POST /Users/Password", f.setPassword)
	f.start(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Header.Get("Authorization") != `MediaBrowser Token="`+MediaServerAPIKey+`"` {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		mux.ServeHTTP(w, req)
	}))
	return f
}

// Password returns the current password of the user with this id.
func (f *MediaServer) Password(id string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, user := range f.users {
		if user.ID == id {
			return user.Password
		}
	}
	return ""
}

func (f *MediaServer) listUsers(w http.ResponseWriter, _ *http.Request) {
	// The real server leaves null fields out.
	type user struct {
		ID            string     `json:"Id"`
		Name          string     `json:"Name"`
		LastLoginDate *time.Time `json:"LastLoginDate,omitempty"`
	}
	f.mu.Lock()
	users := make([]user, 0, len(f.users))
	for _, u := range f.users {
		users = append(users, user{u.ID, u.Name, u.LastLoginDate})
	}
	f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(users)
}

// setPassword removes the password on ResetPassword or an empty NewPw, as the
// real server does.
func (f *MediaServer) setPassword(w http.ResponseWriter, req *http.Request) {
	var body struct {
		NewPw         string
		ResetPassword bool
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if body.ResetPassword {
		body.NewPw = ""
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.users {
		if f.users[i].ID == req.URL.Query().Get("userId") {
			f.users[i].Password = body.NewPw
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}
	w.WriteHeader(http.StatusNotFound)
}
