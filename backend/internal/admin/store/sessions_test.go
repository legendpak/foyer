package store_test

import (
	"bytes"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/legendpak/foyer/backend/internal/admin/store"
)

func signIn(t *testing.T, s *store.Store, admin string) string {
	t.Helper()
	token, err := s.CreateAdminSession(t.Context(), store.NewAdminSession{
		Sub: "sub-" + admin, Username: admin, RefreshToken: "refresh-" + admin,
		IDTokenIssuedAt: time.Unix(1_700_000_100, 0), AuthTime: time.Unix(1_700_000_000, 0),
	})
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func wantNoSession(t *testing.T, s *store.Store, token string) {
	t.Helper()
	if _, err := s.UseAdminSession(t.Context(), token); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("got %v, want ErrNotFound", err)
	}
}

func TestAdminSession(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		s := open(t, config(t.TempDir()))
		start := time.Now().UTC()
		token := signIn(t, s, "admin")
		time.Sleep(time.Minute)

		got, err := s.UseAdminSession(t.Context(), token)
		if err != nil {
			t.Fatal(err)
		}
		want := store.AdminSession{
			Sub: "sub-admin", Username: "admin", RefreshToken: "refresh-admin",
			IDTokenIssuedAt: time.Unix(1_700_000_100, 0).UTC(), AuthTime: time.Unix(1_700_000_000, 0).UTC(),
			CreatedAt: start, LastSeenAt: start.Add(time.Minute), ExpiresAt: start.Add(12 * time.Hour),
		}
		if got != want {
			t.Errorf("got %+v\nwant %+v", got, want)
		}

		issued := time.Unix(1_700_001_000, 0).UTC()
		if err := s.RefreshAdminSession(t.Context(), token, "rotated", issued); err != nil {
			t.Fatal(err)
		}
		want.RefreshToken, want.IDTokenIssuedAt = "rotated", issued
		if got, err := s.UseAdminSession(t.Context(), token); err != nil || got != want {
			t.Errorf("after a refresh: %+v, %v\nwant %+v", got, err, want)
		}

		// Signing out twice is harmless, and audited once.
		for range 2 {
			if err := s.EndAdminSession(t.Context(), token); err != nil {
				t.Fatal(err)
			}
		}
		wantNoSession(t, s, token)
		if err := s.RefreshAdminSession(t.Context(), token, "late", issued); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("refresh after signing out: got %v, want ErrNotFound", err)
		}
		wantEvents(t, s, "admin.signed_in|admin|sub-admin|||", "admin.signed_out|admin|sub-admin|||")
	})
}

func TestAdminSessionUnknownToken(t *testing.T) {
	t.Parallel()
	s := open(t, config(t.TempDir()))
	for _, token := range []string{"", "!", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"} {
		wantNoSession(t, s, token)
		if err := s.EndAdminSession(t.Context(), token); err != nil {
			t.Errorf("ending an unknown session: %v", err)
		}
	}
	wantEvents(t, s)
}

func TestAdminSessionLimits(t *testing.T) {
	t.Parallel()
	tests := map[string]struct{ uses, every time.Duration }{
		"idle":     {0, time.Hour},
		"absolute": {23, 30 * time.Minute},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				dir := t.TempDir()
				s := open(t, config(dir))
				token := signIn(t, s, "admin")
				for range test.uses {
					time.Sleep(test.every)
					if _, err := s.UseAdminSession(t.Context(), token); err != nil {
						t.Fatalf("after %v: %v", test.every, err)
					}
				}
				time.Sleep(test.every)
				wantNoSession(t, s, token)
				if err := s.RefreshAdminSession(t.Context(), token, "late", time.Now()); !errors.Is(err, store.ErrNotFound) {
					t.Errorf("refresh: got %v, want ErrNotFound", err)
				}

				// The row and its refresh token stay until the cleanup.
				live := signIn(t, s, "other")
				if err := s.DeleteEndedAdminSessions(t.Context()); err != nil {
					t.Fatal(err)
				}
				var rows int
				if err := raw(t, dir).QueryRowContext(t.Context(), "SELECT count(*) FROM admin_sessions").Scan(&rows); err != nil {
					t.Fatal(err)
				}
				if rows != 1 {
					t.Errorf("%d sessions left, want only the live one", rows)
				}
				if _, err := s.UseAdminSession(t.Context(), live); err != nil {
					t.Errorf("live session: %v", err)
				}
			})
		})
	}
}

func TestSessionSecretsAreNotStoredInClear(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := open(t, config(dir))
	token := signIn(t, s, "admin")
	var idHash, refreshToken []byte
	err := raw(t, dir).QueryRowContext(t.Context(), "SELECT id_hash, refresh_token FROM admin_sessions").Scan(&idHash, &refreshToken)
	if err != nil {
		t.Fatal(err)
	}
	if len(idHash) != 32 || bytes.Contains([]byte(token), idHash) {
		t.Errorf("stored %x for the session id, want a SHA-256 hash", idHash)
	}
	if bytes.Contains(refreshToken, []byte("refresh-admin")) {
		t.Error("the refresh token is stored in clear")
	}
}

func TestEncryptedValueIsBoundToItsRow(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := open(t, config(dir))
	alice, bob := signIn(t, s, "alice"), signIn(t, s, "bob")
	exec(t, raw(t, dir), `
		UPDATE admin_sessions SET refresh_token = (SELECT refresh_token FROM admin_sessions WHERE username = 'bob')
		WHERE username = 'alice'`)

	if session, err := s.UseAdminSession(t.Context(), alice); !errors.Is(err, store.ErrDecrypt) {
		t.Errorf("a moved value gave %+v, %v; want ErrDecrypt", session, err)
	}
	if _, err := s.UseAdminSession(t.Context(), bob); err != nil {
		t.Errorf("the untouched row: %v", err)
	}
}

func TestKeyRotation(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	with := func(do func(*store.Store), keys ...[]byte) {
		cfg := config(dir)
		cfg.EncryptionKeys = keys
		s, err := store.Open(t.Context(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		do(s)
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
	var refreshed, stale string
	with(func(s *store.Store) { refreshed, stale = signIn(t, s, "alice"), signIn(t, s, "bob") }, key(1))
	with(func(s *store.Store) {
		for _, token := range []string{refreshed, stale} {
			if _, err := s.UseAdminSession(t.Context(), token); err != nil {
				t.Errorf("with the previous key listed: %v", err)
			}
		}
		if err := s.RefreshAdminSession(t.Context(), refreshed, "rotated", time.Now()); err != nil {
			t.Fatal(err)
		}
	}, key(2), key(1))
	with(func(s *store.Store) {
		if session, err := s.UseAdminSession(t.Context(), refreshed); err != nil || session.RefreshToken != "rotated" {
			t.Errorf("written with the current key: %+v, %v", session, err)
		}
		if _, err := s.UseAdminSession(t.Context(), stale); !errors.Is(err, store.ErrDecrypt) {
			t.Errorf("written with a dropped key: got %v, want ErrDecrypt", err)
		}
	}, key(2))
}

func TestAuditLogIsAppendOnly(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := open(t, config(dir))
	want := store.AuditEntry{
		ActorKind: store.ActorMember, ActorSub: "sub-alice", Event: store.EventMediaPasswordRefused,
		InviteID: "invite", MemberSub: "sub-alice", Details: map[string]string{"reason": "weak"},
	}
	if err := s.RecordAudit(t.Context(), want); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{
		"UPDATE audit_log SET event = 'changed'",
		"DELETE FROM audit_log",
		"INSERT OR REPLACE INTO audit_log (id, at, actor_kind, event, details) VALUES (1, 0, 'system', 'changed', '{}')",
	} {
		if _, err := raw(t, dir).ExecContext(t.Context(), query); err == nil {
			t.Errorf("the database accepted %s", query)
		}
	}
	entries, err := s.AuditLog(t.Context(), 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("%d entries, want 1", len(entries))
	}
	got := entries[0]
	if got.ID == 0 || time.Since(got.At) > time.Minute || got.Details["reason"] != "weak" {
		t.Errorf("got %+v", got)
	}
	got.ID, got.At, got.Details, want.Details = 0, time.Time{}, nil, nil
	if got.ActorKind != want.ActorKind || got.ActorSub != want.ActorSub || got.Event != want.Event ||
		got.InviteID != want.InviteID || got.MemberSub != want.MemberSub {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if err := s.RecordAudit(t.Context(), store.AuditEntry{ActorKind: "robot", Event: "x"}); err == nil {
		t.Error("recorded an unknown kind of actor")
	}
}
