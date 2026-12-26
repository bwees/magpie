-- +goose Up
-- gusset compares the start and the last use of a session with its own limits.
DELETE FROM identity_sessions WHERE datetime(expires_at) <= datetime('now');
ALTER TABLE identity_sessions DROP COLUMN expires_at;
ALTER TABLE identity_sessions RENAME COLUMN created_at TO started_at;
ALTER TABLE identity_sessions RENAME COLUMN last_seen_at TO used_at;

-- +goose Down
ALTER TABLE identity_sessions RENAME COLUMN used_at TO last_seen_at;
ALTER TABLE identity_sessions RENAME COLUMN started_at TO created_at;
ALTER TABLE identity_sessions ADD COLUMN expires_at DATETIME NOT NULL DEFAULT '';
UPDATE identity_sessions SET expires_at = strftime('%Y-%m-%d %H:%M:%f', last_seen_at, '+30 days');
