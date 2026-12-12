-- Times are UTC Unix seconds.

CREATE TABLE invites (
    id                             TEXT    NOT NULL PRIMARY KEY,
    token_hash                     BLOB    NOT NULL UNIQUE,
    member_sub                     TEXT    NOT NULL CHECK (member_sub <> ''),
    member_username                TEXT    NOT NULL,
    media_password_step            INTEGER NOT NULL CHECK (media_password_step IN (0, 1)),
    created_at                     INTEGER NOT NULL,
    created_by                     TEXT    NOT NULL CHECK (created_by <> ''),
    expires_at                     INTEGER NOT NULL,
    first_opened_at                INTEGER,
    finished_at                    INTEGER,
    revoked_at                     INTEGER,
    revoked_by                     TEXT    CHECK (revoked_by <> ''), -- an admin's sub, or 'superseded'
    media_account_reuse_allowed_at INTEGER,
    media_account_reuse_allowed_by TEXT    CHECK (media_account_reuse_allowed_by <> ''),
    CHECK ((revoked_at IS NULL) = (revoked_by IS NULL)),
    CHECK ((media_account_reuse_allowed_at IS NULL) = (media_account_reuse_allowed_by IS NULL))
) STRICT;

-- One live Invite per Member. An expired Invite counts until a new one replaces it.
CREATE UNIQUE INDEX invites_live ON invites (member_sub)
WHERE finished_at IS NULL AND revoked_at IS NULL;

CREATE TABLE login_code_issues (
    invite_id TEXT    NOT NULL REFERENCES invites (id),
    issued_at INTEGER NOT NULL
) STRICT;

CREATE INDEX login_code_issues_by_invite ON login_code_issues (invite_id, issued_at);

CREATE TABLE admin_sessions (
    id_hash            BLOB    NOT NULL PRIMARY KEY,
    sub                TEXT    NOT NULL CHECK (sub <> ''),
    username           TEXT    NOT NULL,
    refresh_token      BLOB    NOT NULL, -- encrypted, bound to id_hash
    id_token_issued_at INTEGER NOT NULL,
    auth_time          INTEGER NOT NULL,
    created_at         INTEGER NOT NULL,
    last_seen_at       INTEGER NOT NULL,
    expires_at         INTEGER NOT NULL
) STRICT;

-- invite_id is not a foreign key, so an entry never depends on another table.
CREATE TABLE audit_log (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    at         INTEGER NOT NULL,
    actor_kind TEXT    NOT NULL CHECK (actor_kind IN ('admin', 'member', 'system')),
    actor_sub  TEXT,
    event      TEXT    NOT NULL CHECK (event <> ''),
    invite_id  TEXT,
    member_sub TEXT,
    details    TEXT    NOT NULL CHECK (json_valid(details))
) STRICT;

CREATE TRIGGER audit_log_no_update BEFORE UPDATE ON audit_log
BEGIN
    SELECT RAISE (ABORT, 'audit_log is append-only');
END;

-- INSERT OR REPLACE deletes a row without running the trigger below.
CREATE TRIGGER audit_log_no_replace BEFORE INSERT ON audit_log
WHEN EXISTS (SELECT 1 FROM audit_log WHERE id = NEW.id)
BEGIN
    SELECT RAISE (ABORT, 'audit_log is append-only');
END;

CREATE TRIGGER audit_log_no_delete BEFORE DELETE ON audit_log
BEGIN
    SELECT RAISE (ABORT, 'audit_log is append-only');
END;
