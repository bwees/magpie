-- +goose Up
CREATE TABLE library_watch_history (
    media_file_id  TEXT    NOT NULL REFERENCES library_media_files (id) ON DELETE CASCADE,
    user_id        TEXT    NOT NULL,
    played         BOOLEAN NOT NULL,
    play_count     INTEGER NOT NULL,
    last_played_at DATETIME,
    PRIMARY KEY (media_file_id, user_id)
);

CREATE TABLE library_storage_keeps (
    title_id TEXT     NOT NULL,
    season   INTEGER  NOT NULL,
    kept_at  DATETIME NOT NULL,
    PRIMARY KEY (title_id, season)
);

-- +goose Down
DROP TABLE library_storage_keeps;
DROP TABLE library_watch_history;
