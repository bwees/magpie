-- +goose Up
-- Each row records the steps that ran: download, import, subtitles and transcode. Rows from before this
-- change get the steps their facets show, without times. A row with a file but no download facet does not
-- say where the file came from, so its download step stays empty.
ALTER TABLE activity_pipeline ADD COLUMN steps TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(steps));

UPDATE activity_pipeline SET steps = json_object(
    'download', CASE download
        WHEN 'ACTIVE' THEN json_object('state', 'RUNNING')
        WHEN 'DONE' THEN json_object('state', 'DONE')
        WHEN 'FAILED' THEN json_object('state', 'FAILED', 'reason', note)
        ELSE json_object()
    END,
    'import', CASE
        WHEN file = 'PRESENT' THEN json_object('state', 'DONE')
        WHEN download = 'DONE' THEN json_object('state', 'RUNNING')
        ELSE json_object()
    END,
    'subtitles', CASE
        WHEN subs_chip IS NULL THEN json_object()
        WHEN json_extract(subs_chip, '$.State') = 'PENDING' THEN json_object('state', 'RUNNING')
        WHEN json_array_length(json_extract(subs_chip, '$.Missing')) > 0 THEN json_object('state', 'FAILED')
        ELSE json_object('state', 'DONE')
    END,
    'transcode', CASE json_extract(transcode_chip, '$.State')
        WHEN 'QUEUED' THEN json_object('state', 'QUEUED')
        WHEN 'RUNNING' THEN json_object('state', 'RUNNING', 'job', json_extract(transcode_chip, '$.Job'))
        WHEN 'DONE' THEN json_object('state', 'DONE')
        WHEN 'SKIPPED' THEN json_object('state', 'SKIPPED', 'reason', json_extract(transcode_chip, '$.Reason'))
        WHEN 'FAILED' THEN json_object('state', 'FAILED', 'reason', json_extract(transcode_chip, '$.Reason'))
        ELSE json_object()
    END
);

-- +goose Down
ALTER TABLE activity_pipeline DROP COLUMN steps;
