package store

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// RevokedBySuperseded is Invite.RevokedBy when a newer Invite replaced it,
// rather than an admin's sub.
const RevokedBySuperseded = "superseded"

// An Invite allows this many login codes in any hour.
const (
	loginCodeLimit  = 5
	loginCodeWindow = time.Hour
)

var (
	// ErrInviteNotOpen means the Invite is revoked, finished or expired.
	ErrInviteNotOpen = errors.New("the Invite isn't open")
	// ErrRateLimited means the Invite has had 5 login codes in the last hour.
	ErrRateLimited = errors.New("too many login codes for this Invite")
)

// InviteState is worked out from an Invite's times and never stored.
type InviteState string

// The states an Invite can be in. If several apply, the first one listed wins.
const (
	InviteRevoked  InviteState = "revoked"
	InviteFinished InviteState = "finished"
	InviteExpired  InviteState = "expired"
	InviteOpen     InviteState = "open"
)

// Invite is a stored Invite. A time that hasn't happened is zero.
type Invite struct {
	ID                string
	MemberSub         string
	MemberUsername    string // as it was when the Invite was issued, for display only
	MediaPasswordStep bool
	CreatedAt         time.Time
	CreatedBy         string // an admin's sub
	ExpiresAt         time.Time
	FirstOpenedAt     time.Time
	FinishedAt        time.Time
	RevokedAt         time.Time
	RevokedBy         string // an admin's sub, or RevokedBySuperseded
	// The override that lets this Invite set the Media password of a media
	// account that has been used. It counts only while the Invite is open.
	MediaAccountReuseAllowedAt time.Time
	MediaAccountReuseAllowedBy string // an admin's sub
}

// State works out the Invite's state at a moment.
func (i Invite) State(at time.Time) InviteState {
	switch {
	case !i.RevokedAt.IsZero():
		return InviteRevoked
	case !i.FinishedAt.IsZero():
		return InviteFinished
	case !at.Before(i.ExpiresAt):
		return InviteExpired
	default:
		return InviteOpen
	}
}

// NewInvite is what an admin chooses when issuing an Invite.
type NewInvite struct {
	MemberSub, MemberUsername string
	MediaPasswordStep         bool
	CreatedBy                 string // the admin's sub
}

// IssueInvite creates an Invite and revokes the Member's previous one as
// superseded, unless it was already finished or revoked. The token goes in the Invite's link. It can't be read again.
func (s *Store) IssueInvite(ctx context.Context, n NewInvite) (invite Invite, token string, err error) {
	token, hash := newToken()
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
		at := now()
		invite = Invite{
			ID:                rand.Text(),
			MemberSub:         n.MemberSub,
			MemberUsername:    n.MemberUsername,
			MediaPasswordStep: n.MediaPasswordStep,
			CreatedAt:         at,
			CreatedBy:         n.CreatedBy,
			ExpiresAt:         at.Add(s.cfg.InviteLifetime).Truncate(time.Second),
		}

		var previous string
		err := tx.QueryRowContext(ctx, `
			UPDATE invites SET revoked_at = ?, revoked_by = ?
			WHERE member_sub = ? AND `+inviteIsLive+`
			RETURNING id`, at.Unix(), RevokedBySuperseded, n.MemberSub).Scan(&previous)
		switch {
		case errors.Is(err, sql.ErrNoRows):
		case err != nil:
			return fmt.Errorf("supersede the previous Invite: %w", err)
		default:
			entry := AuditEntry{
				ActorKind: ActorAdmin, ActorSub: n.CreatedBy, Event: EventInviteRevoked,
				InviteID: previous, MemberSub: n.MemberSub, Details: map[string]string{"reason": RevokedBySuperseded},
			}
			if err := recordAudit(ctx, tx, at, entry); err != nil {
				return err
			}
		}

		_, err = tx.ExecContext(ctx, `
			INSERT INTO invites (id, token_hash, member_sub, member_username, media_password_step, created_at, created_by, expires_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			invite.ID, hash, invite.MemberSub, invite.MemberUsername, invite.MediaPasswordStep,
			invite.CreatedAt.Unix(), invite.CreatedBy, invite.ExpiresAt.Unix())
		if err != nil {
			return fmt.Errorf("insert the Invite: %w", err)
		}
		return recordAudit(ctx, tx, at, AuditEntry{
			ActorKind: ActorAdmin, ActorSub: n.CreatedBy, Event: EventInviteIssued,
			InviteID: invite.ID, MemberSub: n.MemberSub,
		})
	})
	if err != nil {
		return Invite{}, "", err
	}
	return invite, token, nil
}

// inviteIsLive matches the index that allows one live Invite per Member. An
// expired Invite is still live here: SQLite can't index on the current time.
const inviteIsLive = "finished_at IS NULL AND revoked_at IS NULL"

const selectInvite = `
	SELECT token_hash, id, member_sub, member_username, media_password_step, created_at, created_by, expires_at,
		first_opened_at, finished_at, revoked_at, coalesce(revoked_by, ''),
		media_account_reuse_allowed_at, coalesce(media_account_reuse_allowed_by, '')
	FROM invites `

func scanInvite(scan func(...any) error) (i Invite, tokenHash []byte, err error) {
	err = scan(&tokenHash, &i.ID, &i.MemberSub, &i.MemberUsername, &i.MediaPasswordStep,
		storedTime{&i.CreatedAt}, &i.CreatedBy, storedTime{&i.ExpiresAt},
		storedTime{&i.FirstOpenedAt}, storedTime{&i.FinishedAt}, storedTime{&i.RevokedAt}, &i.RevokedBy,
		storedTime{&i.MediaAccountReuseAllowedAt}, &i.MediaAccountReuseAllowedBy)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return i, tokenHash, err
}

// InviteByToken returns the Invite whose link holds this token, in any state.
func (s *Store) InviteByToken(ctx context.Context, token string) (Invite, error) {
	hash, ok := hashToken(token)
	if !ok {
		return Invite{}, ErrNotFound
	}
	invite, stored, err := scanInvite(s.db.QueryRowContext(ctx, selectInvite+"WHERE token_hash = ?", hash).Scan)
	if err != nil {
		return Invite{}, err
	}
	// The index only finds the row. This comparison accepts the token.
	if subtle.ConstantTimeCompare(hash, stored) != 1 {
		return Invite{}, ErrNotFound
	}
	return invite, nil
}

// InviteByMember returns the Member's open Invite. There is at most one.
func (s *Store) InviteByMember(ctx context.Context, memberSub string) (Invite, error) {
	invite, _, err := scanInvite(s.db.QueryRowContext(ctx, selectInvite+"WHERE member_sub = ? AND "+inviteIsLive, memberSub).Scan)
	if err != nil {
		return Invite{}, err
	}
	if invite.State(now()) != InviteOpen {
		return Invite{}, ErrNotFound
	}
	return invite, nil
}

// Invites returns every Invite, newest first.
func (s *Store) Invites(ctx context.Context) ([]Invite, error) {
	rows, err := s.db.QueryContext(ctx, selectInvite+"ORDER BY created_at DESC, rowid DESC")
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var invites []Invite
	for rows.Next() {
		invite, _, err := scanInvite(rows.Scan)
		if err != nil {
			return nil, err
		}
		invites = append(invites, invite)
	}
	return invites, rows.Err()
}

// MarkInviteOpened records when the Member first opened the Invite. Later calls
// change nothing.
func (s *Store) MarkInviteOpened(ctx context.Context, id string) error {
	result, err := s.db.ExecContext(ctx,
		"UPDATE invites SET first_opened_at = coalesce(first_opened_at, ?) WHERE id = ?", now().Unix(), id)
	if err != nil {
		return err
	}
	return foundRow(result)
}

// RevokeInvite revokes an open Invite.
func (s *Store) RevokeInvite(ctx context.Context, id, adminSub string) error {
	return s.changeOpenInvite(ctx, id, func(tx *sql.Tx, at time.Time, _ Invite) (AuditEntry, error) {
		_, err := tx.ExecContext(ctx, "UPDATE invites SET revoked_at = ?, revoked_by = ? WHERE id = ?", at.Unix(), adminSub, id)
		return AuditEntry{ActorKind: ActorAdmin, ActorSub: adminSub, Event: EventInviteRevoked}, err
	})
}

// FinishInvite finishes an open Invite, on behalf of its Member.
func (s *Store) FinishInvite(ctx context.Context, id string) error {
	return s.changeOpenInvite(ctx, id, func(tx *sql.Tx, at time.Time, invite Invite) (AuditEntry, error) {
		_, err := tx.ExecContext(ctx, "UPDATE invites SET finished_at = ? WHERE id = ?", at.Unix(), id)
		return AuditEntry{ActorKind: ActorMember, ActorSub: invite.MemberSub, Event: EventOnboardingFinished}, err
	})
}

// AllowMediaAccountReuse lets an open Invite set the Media password even though
// the media account has been used.
func (s *Store) AllowMediaAccountReuse(ctx context.Context, id, adminSub string) error {
	return s.changeOpenInvite(ctx, id, func(tx *sql.Tx, at time.Time, _ Invite) (AuditEntry, error) {
		_, err := tx.ExecContext(ctx, `
			UPDATE invites SET media_account_reuse_allowed_at = ?, media_account_reuse_allowed_by = ?
			WHERE id = ?`, at.Unix(), adminSub, id)
		return AuditEntry{ActorKind: ActorAdmin, ActorSub: adminSub, Event: EventInviteMediaGuardOverridden}, err
	})
}

// changeOpenInvite runs change if the Invite is open, and records the entry it
// returns.
func (s *Store) changeOpenInvite(
	ctx context.Context, id string, change func(*sql.Tx, time.Time, Invite) (AuditEntry, error),
) error {
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		at := now()
		invite, err := openInvite(ctx, tx, at, id)
		if err != nil {
			return err
		}
		entry, err := change(tx, at, invite)
		if err != nil {
			return err
		}
		entry.InviteID, entry.MemberSub = invite.ID, invite.MemberSub
		return recordAudit(ctx, tx, at, entry)
	})
}

func openInvite(ctx context.Context, tx *sql.Tx, at time.Time, id string) (Invite, error) {
	invite, _, err := scanInvite(tx.QueryRowContext(ctx, selectInvite+"WHERE id = ?", id).Scan)
	if err != nil {
		return Invite{}, err
	}
	if state := invite.State(at); state != InviteOpen {
		return Invite{}, fmt.Errorf("%w: it is %s", ErrInviteNotOpen, state)
	}
	return invite, nil
}

// ReserveLoginCode counts one login code against an open Invite's limit, or
// returns ErrRateLimited. Call it before asking the identity provider for the
// code, so parallel calls can't pass the limit. A reserved code counts even if
// the identity provider then fails.
func (s *Store) ReserveLoginCode(ctx context.Context, inviteID string) error {
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		at := now()
		if _, err := openInvite(ctx, tx, at, inviteID); err != nil {
			return err
		}
		var recent int
		err := tx.QueryRowContext(ctx, "SELECT count(*) FROM login_code_issues WHERE invite_id = ? AND issued_at > ?",
			inviteID, at.Add(-loginCodeWindow).Unix()).Scan(&recent)
		if err != nil {
			return err
		}
		if recent >= loginCodeLimit {
			return ErrRateLimited
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO login_code_issues (invite_id, issued_at) VALUES (?, ?)", inviteID, at.Unix())
		return err
	})
}
