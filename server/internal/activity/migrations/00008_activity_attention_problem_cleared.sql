-- +goose Up
-- A dismissed item records when its problem cleared, so Undo does not show it again.
ALTER TABLE activity_attention ADD COLUMN problem_cleared_at DATETIME;
UPDATE activity_attention SET problem_cleared_at = cleared_at WHERE dismissed_at IS NOT NULL AND cleared_event_id IS NOT NULL;

-- +goose Down
ALTER TABLE activity_attention DROP COLUMN problem_cleared_at;
