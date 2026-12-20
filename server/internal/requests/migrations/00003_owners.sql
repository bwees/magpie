-- +goose Up
CREATE TABLE requests_owners (
    title_id TEXT NOT NULL,
    user_id  TEXT NOT NULL,
    PRIMARY KEY (title_id, user_id)
);

-- Every approved request already linked to its Title makes its user an owner. Titles with no request get
-- the admins as owners when the server starts.
INSERT OR IGNORE INTO requests_owners (title_id, user_id)
SELECT title_id, user_id FROM requests_requests
WHERE title_id IS NOT NULL AND status IN ('APPROVED', 'PROCESSING', 'PARTIALLY_AVAILABLE', 'AVAILABLE');

-- +goose Down
DROP TABLE requests_owners;
