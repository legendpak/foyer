package store_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/legendpak/foyer/backend/internal/admin/store"
)

func issue(t *testing.T, s *store.Store, member string) (store.Invite, string) {
	t.Helper()
	invite, token, err := s.IssueInvite(t.Context(), store.NewInvite{
		MemberSub: "sub-" + member, MemberUsername: member, MediaPasswordStep: true, CreatedBy: "sub-admin",
	})
	if err != nil {
		t.Fatal(err)
	}
	return invite, token
}

func byToken(t *testing.T, s *store.Store, token string) store.Invite {
	t.Helper()
	invite, err := s.InviteByToken(t.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	return invite
}

// events returns the audit log without times and ids, oldest first.
func events(t *testing.T, s *store.Store) []string {
	t.Helper()
	entries, err := s.AuditLog(t.Context(), 100)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, e := range slices.Backward(entries) {
		lines = append(lines, strings.Join([]string{
			string(e.Event), string(e.ActorKind), e.ActorSub, e.InviteID, e.MemberSub, e.Details["reason"],
		}, "|"))
	}
	return lines
}

func wantEvents(t *testing.T, s *store.Store, want ...string) {
	t.Helper()
	if got := events(t, s); !slices.Equal(got, want) {
		t.Errorf("audit log\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestInviteState(t *testing.T) {
	t.Parallel()
	expiry := time.Date(2026, 1, 8, 0, 0, 0, 0, time.UTC)
	before, after := expiry.Add(-time.Second), expiry.Add(time.Second)
	tests := map[string]struct {
		invite store.Invite
		now    time.Time
		want   store.InviteState
	}{
		"open until it expires":            {store.Invite{ExpiresAt: expiry}, before, store.InviteOpen},
		"expired at its expiry":            {store.Invite{ExpiresAt: expiry}, expiry, store.InviteExpired},
		"finished wins over open":          {store.Invite{ExpiresAt: expiry, FinishedAt: before}, before, store.InviteFinished},
		"finished wins over expired":       {store.Invite{ExpiresAt: expiry, FinishedAt: before}, after, store.InviteFinished},
		"revoked wins over open":           {store.Invite{ExpiresAt: expiry, RevokedAt: before}, before, store.InviteRevoked},
		"revoked wins over expired":        {store.Invite{ExpiresAt: expiry, RevokedAt: before}, after, store.InviteRevoked},
		"revoked wins over finished":       {store.Invite{ExpiresAt: expiry, RevokedAt: before, FinishedAt: before}, before, store.InviteRevoked},
		"revoked wins over all the others": {store.Invite{ExpiresAt: expiry, RevokedAt: before, FinishedAt: before}, after, store.InviteRevoked},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := test.invite.State(test.now); got != test.want {
				t.Errorf("got %s, want %s", got, test.want)
			}
		})
	}
}

func TestIssueInvite(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := open(t, config(dir))
	issued, token := issue(t, s, "alice")

	if len(token) != 43 { // 32 bytes in unpadded base64
		t.Errorf("token has %d characters, want 43", len(token))
	}
	if got := issued.ExpiresAt.Sub(issued.CreatedAt); got != 7*24*time.Hour {
		t.Errorf("lasts %v, want 7 days", got)
	}
	if issued.ID == "" || issued.MemberSub != "sub-alice" || issued.MemberUsername != "alice" ||
		!issued.MediaPasswordStep || issued.CreatedBy != "sub-admin" {
		t.Errorf("issued %+v", issued)
	}
	if got := byToken(t, s, token); got != issued {
		t.Errorf("by token: %+v\nwant %+v", got, issued)
	}
	if got, err := s.InviteByMember(t.Context(), "sub-alice"); err != nil || got != issued {
		t.Errorf("by Member: %+v, %v\nwant %+v", got, err, issued)
	}
	wantEvents(t, s, "invite.issued|admin|sub-admin|"+issued.ID+"|sub-alice|")

	var hash []byte
	if err := raw(t, dir).QueryRowContext(t.Context(), "SELECT token_hash FROM invites").Scan(&hash); err != nil {
		t.Fatal(err)
	}
	if len(hash) != 32 || strings.Contains(token, string(hash)) {
		t.Errorf("stored %x for the token, want a SHA-256 hash", hash)
	}
}

func TestInviteLookupsFindNothing(t *testing.T) {
	t.Parallel()
	s := open(t, config(t.TempDir()))
	_, token := issue(t, s, "alice")
	for name, token := range map[string]string{
		"empty": "", "not base64": "!", "unknown": strings.Repeat("A", 43), "too long": token + "AAAA",
	} {
		if _, err := s.InviteByToken(t.Context(), token); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("%s token: got %v, want ErrNotFound", name, err)
		}
	}
	if _, err := s.InviteByMember(t.Context(), "sub-bob"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("Member without an Invite: got %v, want ErrNotFound", err)
	}
}

func TestSecondInviteSupersedesTheFirst(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := open(t, config(dir))
	first, firstToken := issue(t, s, "alice")
	other, otherToken := issue(t, s, "bob")
	second, secondToken := issue(t, s, "alice")

	old := byToken(t, s, firstToken)
	if old.State(time.Now()) != store.InviteRevoked || old.RevokedBy != "superseded" || old.RevokedAt != second.CreatedAt {
		t.Errorf("first Invite is %+v, want it superseded", old)
	}
	for _, token := range []string{otherToken, secondToken} {
		if got := byToken(t, s, token).State(time.Now()); got != store.InviteOpen {
			t.Errorf("Invite is %s, want open", got)
		}
	}
	if got, err := s.InviteByMember(t.Context(), "sub-alice"); err != nil || got.ID != second.ID {
		t.Errorf("Member's Invite is %s, %v; want %s", got.ID, err, second.ID)
	}
	wantEvents(
		t, s,
		"invite.issued|admin|sub-admin|"+first.ID+"|sub-alice|",
		"invite.issued|admin|sub-admin|"+other.ID+"|sub-bob|",
		"invite.revoked|admin|sub-admin|"+first.ID+"|sub-alice|superseded",
		"invite.issued|admin|sub-admin|"+second.ID+"|sub-alice|",
	)

	// The database itself refuses a second live Invite.
	_, err := raw(t, dir).ExecContext(t.Context(), "UPDATE invites SET revoked_at = NULL, revoked_by = NULL WHERE id = ?", first.ID)
	if err == nil {
		t.Error("the database accepted two live Invites for one Member")
	}
}

// TestFailedIssueKeepsTheFirstInvite shows that superseding and issuing are one
// transaction.
func TestFailedIssueKeepsTheFirstInvite(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := open(t, config(dir))
	_, token := issue(t, s, "alice")
	before := events(t, s)
	exec(t, raw(t, dir), "CREATE TRIGGER fail BEFORE INSERT ON invites BEGIN SELECT RAISE (ABORT, 'no'); END")

	_, _, err := s.IssueInvite(t.Context(), store.NewInvite{MemberSub: "sub-alice", MemberUsername: "alice", CreatedBy: "sub-admin"})
	if err == nil {
		t.Fatal("issued")
	}
	if got := byToken(t, s, token).State(time.Now()); got != store.InviteOpen {
		t.Errorf("first Invite is %s, want open", got)
	}
	wantEvents(t, s, before...)
}

func TestOpenInviteChanges(t *testing.T) {
	t.Parallel()
	changes := map[string]struct {
		do    func(*testing.T, *store.Store, string) error
		check func(store.Invite) bool
		event string // ID stands for the Invite's id
	}{
		"revoke": {
			func(t *testing.T, s *store.Store, id string) error {
				return s.RevokeInvite(t.Context(), id, "sub-other")
			},
			func(i store.Invite) bool { return i.RevokedAt != time.Time{} && i.RevokedBy == "sub-other" },
			"invite.revoked|admin|sub-other|ID|sub-alice|",
		},
		"finish": {
			func(t *testing.T, s *store.Store, id string) error { return s.FinishInvite(t.Context(), id) },
			func(i store.Invite) bool { return i.FinishedAt != time.Time{} },
			"onboarding.finished|member|sub-alice|ID|sub-alice|",
		},
		"allow media account reuse": {
			func(t *testing.T, s *store.Store, id string) error {
				return s.AllowMediaAccountReuse(t.Context(), id, "sub-other")
			},
			func(i store.Invite) bool {
				return i.MediaAccountReuseAllowedAt != time.Time{} && i.MediaAccountReuseAllowedBy == "sub-other"
			},
			"invite.media_guard_overridden|admin|sub-other|ID|sub-alice|",
		},
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := open(t, config(t.TempDir()))
			invite, token := issue(t, s, "alice")
			if err := change.do(t, s, invite.ID); err != nil {
				t.Fatal(err)
			}
			if got := byToken(t, s, token); !change.check(got) {
				t.Errorf("Invite is %+v", got)
			}
			wantEvents(
				t, s,
				"invite.issued|admin|sub-admin|"+invite.ID+"|sub-alice|",
				strings.ReplaceAll(change.event, "ID", invite.ID),
			)
		})

		t.Run(name+" refuses an Invite that isn't open", func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				s := open(t, config(t.TempDir()))
				revoked, _ := issue(t, s, "alice")
				finished, _ := issue(t, s, "bob")
				if err := s.RevokeInvite(t.Context(), revoked.ID, "sub-admin"); err != nil {
					t.Fatal(err)
				}
				if err := s.FinishInvite(t.Context(), finished.ID); err != nil {
					t.Fatal(err)
				}
				expired, _ := issue(t, s, "carol")
				time.Sleep(7 * 24 * time.Hour)
				before, err := s.Invites(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				log := events(t, s)

				for _, invite := range []store.Invite{revoked, finished, expired} {
					if err := change.do(t, s, invite.ID); !errors.Is(err, store.ErrInviteNotOpen) {
						t.Errorf("%s: got %v, want ErrInviteNotOpen", invite.MemberUsername, err)
					}
					if _, err := s.InviteByMember(t.Context(), invite.MemberSub); !errors.Is(err, store.ErrNotFound) {
						t.Errorf("%s's Invite: got %v, want ErrNotFound", invite.MemberUsername, err)
					}
				}
				if err := change.do(t, s, "unknown"); !errors.Is(err, store.ErrNotFound) {
					t.Errorf("unknown Invite: got %v, want ErrNotFound", err)
				}
				if after, err := s.Invites(t.Context()); err != nil || !slices.Equal(after, before) {
					t.Errorf("Invites changed to %+v, %v", after, err)
				}
				wantEvents(t, s, log...)
			})
		})
	}
}

func TestInviteChangesNeedAnAdmin(t *testing.T) {
	t.Parallel()
	s := open(t, config(t.TempDir()))
	invite, token := issue(t, s, "alice")
	if err := s.RevokeInvite(t.Context(), invite.ID, ""); err == nil {
		t.Error("revoked by nobody")
	}
	if err := s.AllowMediaAccountReuse(t.Context(), invite.ID, ""); err == nil {
		t.Error("overridden by nobody")
	}
	if _, _, err := s.IssueInvite(t.Context(), store.NewInvite{MemberSub: "sub-alice", MemberUsername: "alice"}); err == nil {
		t.Error("issued by nobody")
	}
	if got := byToken(t, s, token); got != invite {
		t.Errorf("Invite changed to %+v", got)
	}
}

func TestFirstOpenIsKept(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		s := open(t, config(t.TempDir()))
		invite, token := issue(t, s, "alice")
		time.Sleep(time.Minute)
		for range 2 {
			if err := s.MarkInviteOpened(t.Context(), invite.ID); err != nil {
				t.Fatal(err)
			}
			time.Sleep(time.Minute)
		}
		if got, want := byToken(t, s, token).FirstOpenedAt, invite.CreatedAt.Add(time.Minute); !got.Equal(want) {
			t.Errorf("first opened at %v, want %v", got, want)
		}
		if err := s.MarkInviteOpened(t.Context(), "unknown"); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("unknown Invite: got %v, want ErrNotFound", err)
		}
		wantEvents(t, s, "invite.issued|admin|sub-admin|"+invite.ID+"|sub-alice|")
	})
}

func TestInvitesNewestFirst(t *testing.T) {
	t.Parallel()
	s := open(t, config(t.TempDir()))
	var want []string
	for _, member := range []string{"alice", "bob", "carol"} {
		invite, _ := issue(t, s, member)
		want = append(want, invite.ID)
	}
	slices.Reverse(want)
	invites, err := s.Invites(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, invite := range invites {
		got = append(got, invite.ID)
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestLoginCodeLimit(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		s := open(t, config(t.TempDir()))
		alice, _ := issue(t, s, "alice")
		bob, _ := issue(t, s, "bob")
		for i := range 5 {
			if err := s.ReserveLoginCode(t.Context(), alice.ID); err != nil {
				t.Fatalf("code %d: %v", i+1, err)
			}
			time.Sleep(time.Minute)
		}
		if err := s.ReserveLoginCode(t.Context(), alice.ID); !errors.Is(err, store.ErrRateLimited) {
			t.Errorf("sixth code: got %v, want ErrRateLimited", err)
		}
		if err := s.ReserveLoginCode(t.Context(), bob.ID); err != nil {
			t.Errorf("another Invite's code: %v", err)
		}

		// An hour after the first code, one more is allowed. The refused one
		// didn't count.
		time.Sleep(55 * time.Minute)
		if err := s.ReserveLoginCode(t.Context(), alice.ID); err != nil {
			t.Errorf("code after an hour: %v", err)
		}
		if err := s.ReserveLoginCode(t.Context(), alice.ID); !errors.Is(err, store.ErrRateLimited) {
			t.Errorf("second code after an hour: got %v, want ErrRateLimited", err)
		}

		if err := s.RevokeInvite(t.Context(), bob.ID, "sub-admin"); err != nil {
			t.Fatal(err)
		}
		if err := s.ReserveLoginCode(t.Context(), bob.ID); !errors.Is(err, store.ErrInviteNotOpen) {
			t.Errorf("revoked Invite: got %v, want ErrInviteNotOpen", err)
		}
		if err := s.ReserveLoginCode(t.Context(), "unknown"); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("unknown Invite: got %v, want ErrNotFound", err)
		}
	})
}
