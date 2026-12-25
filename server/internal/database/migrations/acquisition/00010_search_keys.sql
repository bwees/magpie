-- +goose Up
-- The queued search jobs are gone with the old queue, and a key that stays prevents the same search for ever.
DELETE FROM acquisition_search_jobs;
