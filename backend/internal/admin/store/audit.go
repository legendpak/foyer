package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"
)

// ActorKind says who caused an audit entry.
type ActorKind string

// The kinds of actor.
const (
	ActorAdmin  ActorKind = "admin"
	ActorMember ActorKind = "member"
	ActorSystem ActorKind = "system"
)

// Event names what an audit entry records.
type Event string

// Events the store writes itself, with the change they record.
const (
	EventInviteIssued               Event = "invite.issued"
	EventInviteRevoked              Event = "invite.revoked"
	EventInviteMediaGuardOverridden Event = "invite.media_guard_overridden"
	EventOnboardingFinished         Event = "onboarding.finished"
	EventAdminSignedIn              Event = "admin.signed_in"
	EventAdminSignedOut             Event = "admin.signed_out"
)

// Events the caller writes with RecordAudit.
const (
	EventLoginCodeIssued      Event = "onboarding.login_code_issued"
	EventLoginCodeRefused     Event = "onboarding.login_code_refused"
	EventMediaPasswordSet     Event = "onboarding.media_password_set"
	EventMediaPasswordRefused Event = "onboarding.media_password_refused"
	EventAdminSignInRefused   Event = "admin.sign_in_refused"
)

// AuditEntry is one line of the audit log. It must never hold a password, a
// token or an IP address.
type AuditEntry struct {
	// ID and At are set by the store.
	ID int64
	At time.Time

	ActorKind ActorKind
	ActorSub  string // empty if unknown, or for the system
	Event     Event
	InviteID  string            // empty if the event isn't about an Invite
	MemberSub string            // empty if the event isn't about a Member
	Details   map[string]string // such as "reason"
}

// RecordAudit adds an entry to the audit log. Nothing changes or removes one.
func (s *Store) RecordAudit(ctx context.Context, entry AuditEntry) error {
	return inTx(ctx, s.db, func(tx *sql.Tx) error { return recordAudit(ctx, tx, now(), entry) })
}

func recordAudit(ctx context.Context, tx *sql.Tx, at time.Time, entry AuditEntry) error {
	details := []byte("{}")
	if len(entry.Details) > 0 {
		var err error
		if details, err = json.Marshal(entry.Details); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO audit_log (at, actor_kind, actor_sub, event, invite_id, member_sub, details)
		VALUES (?, ?, nullif(?, ''), ?, nullif(?, ''), nullif(?, ''), ?)`,
		at.Unix(), entry.ActorKind, entry.ActorSub, entry.Event, entry.InviteID, entry.MemberSub, string(details))
	if err != nil {
		return fmt.Errorf("record %s: %w", entry.Event, err)
	}
	return nil
}

// AuditLog returns the latest entries, newest first.
func (s *Store) AuditLog(ctx context.Context, limit int) ([]AuditEntry, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, at, actor_kind, coalesce(actor_sub, ''), event, coalesce(invite_id, ''), coalesce(member_sub, ''), details
		FROM audit_log ORDER BY id DESC LIMIT ?`, max(limit, 0))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var entries []AuditEntry
	for rows.Next() {
		var entry AuditEntry
		var details []byte
		err := rows.Scan(&entry.ID, optionalTime{&entry.At}, &entry.ActorKind, &entry.ActorSub, &entry.Event,
			&entry.InviteID, &entry.MemberSub, &details)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(details, &entry.Details); err != nil {
			return nil, fmt.Errorf("audit entry %d: %w", entry.ID, err)
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}
