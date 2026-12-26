-- 0002_sessions.sql: the sessions of the login.
--
-- The key is a keyed hash of the token in the cookie, so a copy of the
-- database does not contain anything a visitor could log in with. The end of
-- the session is a Unix time in seconds.

CREATE TABLE sessions (
    key        BLOB    PRIMARY KEY,
    expires_at INTEGER NOT NULL
) WITHOUT ROWID;
