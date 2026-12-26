-- 0004_category.sql: an optional category per entry.
--
-- The category is a plain text. A category exists as long as an entry uses
-- it, so there is nothing to manage. The empty text means no category.

ALTER TABLE entries ADD COLUMN category TEXT NOT NULL DEFAULT '';
