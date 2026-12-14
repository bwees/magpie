-- +goose Up
-- Attention items get a cause, a scope and a subject, and each item has its own snooze and dismissal.
-- A dismissed item is cleared without a clearing event. Muted titles hide their problems.
ALTER TABLE activity_attention ADD COLUMN cause TEXT NOT NULL DEFAULT '';
ALTER TABLE activity_attention ADD COLUMN scope TEXT NOT NULL DEFAULT '';
ALTER TABLE activity_attention ADD COLUMN subject TEXT NOT NULL DEFAULT '';
ALTER TABLE activity_attention ADD COLUMN job_id TEXT;
ALTER TABLE activity_attention ADD COLUMN snoozed_until DATETIME;
ALTER TABLE activity_attention ADD COLUMN dismissed_at DATETIME;

UPDATE activity_attention SET cause = CASE kind
    WHEN 'REQUEST_PENDING' THEN 'REQUEST'
    WHEN 'ISSUE_OPEN' THEN 'ISSUE_OTHER'
    WHEN 'PIPELINE_FAILED' THEN CASE action WHEN 'SEARCH_AGAIN' THEN 'NO_ACCEPTED_RELEASE' ELSE 'PIPELINE_FAILED' END
    WHEN 'AGENT_OFFLINE' THEN 'AGENT_OFFLINE'
    WHEN 'SERVICE_DOWN' THEN 'SERVICE_DOWN'
    WHEN 'TRANSCODE_FAILED' THEN 'TRANSCODE_FAILED'
    ELSE ''
END;
UPDATE activity_attention SET dismissed_at = cleared_at WHERE cleared_at IS NOT NULL AND cleared_event_id IS NULL;

CREATE TABLE activity_attention_mutes (
    title_id TEXT PRIMARY KEY,
    muted_at DATETIME NOT NULL
);

-- A notification about a problem names its attention item, so the bell shows when the problem cleared.
ALTER TABLE activity_notifications ADD COLUMN attention_kind TEXT NOT NULL DEFAULT '';
ALTER TABLE activity_notifications ADD COLUMN attention_ref TEXT NOT NULL DEFAULT '';
ALTER TABLE activity_notifications ADD COLUMN resolved_at DATETIME;
CREATE INDEX activity_notifications_attention ON activity_notifications (attention_kind, attention_ref);

-- History rows about no title name their agent, service or request, so the log groups them into runs.
ALTER TABLE activity_history ADD COLUMN topic TEXT NOT NULL DEFAULT '';
ALTER TABLE activity_history ADD COLUMN topic_name TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE activity_history DROP COLUMN topic_name;
ALTER TABLE activity_history DROP COLUMN topic;
DROP INDEX activity_notifications_attention;
ALTER TABLE activity_notifications DROP COLUMN resolved_at;
ALTER TABLE activity_notifications DROP COLUMN attention_ref;
ALTER TABLE activity_notifications DROP COLUMN attention_kind;
DROP TABLE activity_attention_mutes;
ALTER TABLE activity_attention DROP COLUMN dismissed_at;
ALTER TABLE activity_attention DROP COLUMN snoozed_until;
ALTER TABLE activity_attention DROP COLUMN job_id;
ALTER TABLE activity_attention DROP COLUMN subject;
ALTER TABLE activity_attention DROP COLUMN scope;
ALTER TABLE activity_attention DROP COLUMN cause;
