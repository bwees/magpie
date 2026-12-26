-- +goose Up
-- An event has exactly one delivery now, so an issue reruns one time without a record.
DROP TABLE subtitles_issue_reruns;

-- +goose Down
CREATE TABLE subtitles_issue_reruns (
    issue_id   TEXT PRIMARY KEY,
    handled_at DATETIME NOT NULL
);
