package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// AdminSession is a live Admin session.
type AdminSession struct {
	Sub, Username   string
	RefreshToken    string
	IDTokenIssuedAt time.Time
	AuthTime        time.Time
	CreatedAt       time.Time
	LastSeenAt      time.Time
	ExpiresAt       time.Time // the absolute limit
}

// NewAdminSession is what a sign-in provides.
type NewAdminSession struct {
	Sub, Username   string
	RefreshToken    string
	IDTokenIssuedAt time.Time
	AuthTime        time.Time
}

// sessionIsLive is true until a session reaches a limit. Its parameters are the
// current time and idleSince.
const sessionIsLive = "expires_at > ? AND last_seen_at > ?"

func refreshTokenPlace(idHash []byte) place {
	return place{column: "admin_sessions.refresh_token", row: idHash}
}

// CreateAdminSession signs an admin in. The token it returns is the session
// cookie's value. Only its hash is stored.
func (s *Store) CreateAdminSession(ctx context.Context, n NewAdminSession) (token string, err error) {
	token, hash := newToken()
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
		at := now()
		_, err := tx.ExecContext(ctx, `
			INSERT INTO admin_sessions
				(id_hash, sub, username, refresh_token, id_token_issued_at, auth_time, created_at, last_seen_at, expires_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			hash, n.Sub, n.Username, s.cipher.encrypt(n.RefreshToken, refreshTokenPlace(hash)),
			n.IDTokenIssuedAt.Unix(), n.AuthTime.Unix(), at.Unix(), at.Unix(), at.Add(s.cfg.SessionMax).Unix())
		if err != nil {
			return fmt.Errorf("insert the Admin session: %w", err)
		}
		return recordAudit(ctx, tx, at, AuditEntry{ActorKind: ActorAdmin, ActorSub: n.Sub, Event: EventAdminSignedIn})
	})
	if err != nil {
		return "", err
	}
	return token, nil
}

// UseAdminSession returns a live session and restarts its idle limit.
func (s *Store) UseAdminSession(ctx context.Context, token string) (AdminSession, error) {
	hash, ok := hashToken(token)
	if !ok {
		return AdminSession{}, ErrNotFound
	}
	at := now()
	var session AdminSession
	var refreshToken []byte
	err := s.db.QueryRowContext(ctx, `
		UPDATE admin_sessions SET last_seen_at = ?
		WHERE id_hash = ? AND `+sessionIsLive+`
		RETURNING sub, username, refresh_token, id_token_issued_at, auth_time, created_at, last_seen_at, expires_at`,
		at.Unix(), hash, at.Unix(), s.idleSince(at)).Scan(
		&session.Sub, &session.Username, &refreshToken, storedTime{&session.IDTokenIssuedAt}, storedTime{&session.AuthTime},
		storedTime{&session.CreatedAt}, storedTime{&session.LastSeenAt}, storedTime{&session.ExpiresAt})
	if errors.Is(err, sql.ErrNoRows) {
		return AdminSession{}, ErrNotFound
	}
	if err != nil {
		return AdminSession{}, err
	}
	if session.RefreshToken, err = s.cipher.decrypt(refreshToken, refreshTokenPlace(hash)); err != nil {
		return AdminSession{}, err
	}
	return session, nil
}

// RefreshAdminSession stores the refresh token and ID token issue time that a
// refresh returned for a live session.
func (s *Store) RefreshAdminSession(ctx context.Context, token, refreshToken string, idTokenIssuedAt time.Time) error {
	hash, ok := hashToken(token)
	if !ok {
		return ErrNotFound
	}
	at := now()
	result, err := s.db.ExecContext(ctx, `
		UPDATE admin_sessions SET refresh_token = ?, id_token_issued_at = ?
		WHERE id_hash = ? AND `+sessionIsLive,
		s.cipher.encrypt(refreshToken, refreshTokenPlace(hash)), idTokenIssuedAt.Unix(), hash, at.Unix(), s.idleSince(at))
	if err != nil {
		return err
	}
	return foundRow(result)
}

// EndAdminSession signs an admin out, deleting the session and its refresh
// token. It does nothing if there is no such session.
func (s *Store) EndAdminSession(ctx context.Context, token string) error {
	hash, ok := hashToken(token)
	if !ok {
		return nil
	}
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		var sub string
		err := tx.QueryRowContext(ctx, "DELETE FROM admin_sessions WHERE id_hash = ? RETURNING sub", hash).Scan(&sub)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		return recordAudit(ctx, tx, now(), AuditEntry{ActorKind: ActorAdmin, ActorSub: sub, Event: EventAdminSignedOut})
	})
}

// DeleteEndedAdminSessions deletes the sessions that passed a limit, with their
// refresh tokens.
func (s *Store) DeleteEndedAdminSessions(ctx context.Context) error {
	at := now()
	_, err := s.db.ExecContext(ctx, "DELETE FROM admin_sessions WHERE NOT ("+sessionIsLive+")",
		at.Unix(), s.idleSince(at))
	return err
}

// idleSince is the latest last_seen_at that has reached the idle limit.
func (s *Store) idleSince(at time.Time) int64 { return at.Add(-s.cfg.SessionIdle).Unix() }
