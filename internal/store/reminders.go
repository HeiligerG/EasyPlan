package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/HeiligerG/EasyPlan/internal/plan"
)

// RemindedUntil returns the last day the reminders have dealt with. The zero
// time means that there was no check yet.
func (s *Store) RemindedUntil(ctx context.Context) (time.Time, error) {
	var value string
	err := s.db.QueryRowContext(ctx, `SELECT reminded_until FROM reminders WHERE id = 1`).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("store: cannot read the state of the reminders: %w", err)
	}
	day, err := plan.ParseDate(value)
	if err != nil {
		return time.Time{}, fmt.Errorf("store: cannot read the state of the reminders: %w", err)
	}
	return day, nil
}

// SetRemindedUntil stores the last day the reminders have dealt with.
func (s *Store) SetRemindedUntil(ctx context.Context, day time.Time) error {
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO reminders (id, reminded_until) VALUES (1, ?)
		 ON CONFLICT (id) DO UPDATE SET reminded_until = excluded.reminded_until`,
		plan.FormatDate(day)); err != nil {
		return fmt.Errorf("store: cannot store the state of the reminders: %w", err)
	}
	return nil
}
