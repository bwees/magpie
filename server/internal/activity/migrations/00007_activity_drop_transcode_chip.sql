-- +goose Up
-- The steps column holds the transcode state, so the transcode chip column has no use.
ALTER TABLE activity_pipeline DROP COLUMN transcode_chip;

-- +goose Down
ALTER TABLE activity_pipeline ADD COLUMN transcode_chip TEXT CHECK (transcode_chip IS NULL OR json_valid(transcode_chip));
