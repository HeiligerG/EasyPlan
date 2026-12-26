-- 0003_reminders.sql: how far the reminders got.
--
-- The table holds at most one row. The reminders have dealt with the payments up
-- to and including the day reminded_until, so a restart repeats nothing.

CREATE TABLE reminders (
    id             INTEGER PRIMARY KEY CHECK (id = 1),
    reminded_until TEXT    NOT NULL
);
