-- +goose Up
-- gusset has the jobs and the schedules now, and it runs event handlers in the transaction of the publisher.
DROP TABLE platform_processed_events;
DROP TABLE platform_handler_queue;
DROP TABLE platform_subscriptions;
DROP TABLE platform_outbox;
DROP TABLE platform_schedules;
DROP TABLE IF EXISTS backlite_tasks;
DROP TABLE IF EXISTS backlite_tasks_completed;
