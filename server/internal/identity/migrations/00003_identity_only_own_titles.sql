-- +goose Up
ALTER TABLE identity_users ADD COLUMN only_own_titles BOOLEAN NOT NULL DEFAULT FALSE;

-- +goose Down
ALTER TABLE identity_users DROP COLUMN only_own_titles;
