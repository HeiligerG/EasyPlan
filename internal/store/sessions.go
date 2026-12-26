package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// CreateSession stores a new session and removes the sessions that are over.
//
// The key identifies the session. It has to be a hash of the token, the token
// itself never belongs into the database.
func (s *Store) CreateSession(ctx context.Context, key []byte, now, expires time.Time) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, now.Unix()); err != nil {
		return fmt.Errorf("store: cannot remove the old sessions: %w", err)
	}
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO sessions (key, expires_at) VALUES (?, ?)`, key, expires.Unix()); err != nil {
		return fmt.Errorf("store: cannot create the session: %w", err)
	}
	return nil
}

// SessionExpiry returns the end of the session.
//
// A session that does not exist or that is over leads to ErrNotFound.
func (s *Store) SessionExpiry(ctx context.Context, key []byte, now time.Time) (time.Time, error) {
	var expires int64
	err := s.db.QueryRowContext(ctx,
		`SELECT expires_at FROM sessions WHERE key = ? AND expires_at > ?`, key, now.Unix()).Scan(&expires)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, ErrNotFound
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("store: cannot read the session: %w", err)
	}
	return time.Unix(expires, 0), nil
}

// ExtendSession moves the end of the session. A session that was removed in
// the meantime does not come back.
func (s *Store) ExtendSession(ctx context.Context, key []byte, expires time.Time) error {
	if _, err := s.db.ExecContext(ctx,
		`UPDATE sessions SET expires_at = ? WHERE key = ?`, expires.Unix(), key); err != nil {
		return fmt.Errorf("store: cannot extend the session: %w", err)
	}
	return nil
}

// DeleteSession removes one session. A session that does not exist is not an
// error, the result is the same.
func (s *Store) DeleteSession(ctx context.Context, key []byte) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE key = ?`, key); err != nil {
		return fmt.Errorf("store: cannot delete the session: %w", err)
	}
	return nil
}

// DeleteAllSessions removes every session, so every device has to log in
// again.
func (s *Store) DeleteAllSessions(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sessions`); err != nil {
		return fmt.Errorf("store: cannot delete the sessions: %w", err)
	}
	return nil
}
