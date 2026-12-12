package store_test

import (
	"testing"
	"time"

	"github.com/legendpak/foyer/backend/internal/admin/store"
)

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
