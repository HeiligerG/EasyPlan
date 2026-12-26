package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

// TestSessions_live_until_they_expire_or_are_removed checks the life of a
// session in the database.
func TestSessions_live_until_they_expire_or_are_removed(t *testing.T) {
	s, err := OpenMemory()
	if err != nil {
		t.Fatalf("OpenMemory() failed: %v", err)
	}
	defer s.Close()

	ctx := context.Background()
	now := time.Unix(1_800_000_000, 0)
	phone, laptop := []byte("phone"), []byte("laptop")

	exists := func(key []byte, at time.Time) bool {
		t.Helper()
		_, err := s.SessionExpiry(ctx, key, at)
		if err != nil && !errors.Is(err, ErrNotFound) {
			t.Fatalf("SessionExpiry() failed: %v", err)
		}
		return err == nil
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	must(s.CreateSession(ctx, phone, now, now.Add(time.Hour)))
	if !exists(phone, now.Add(59*time.Minute)) {
		t.Error("the session is gone before its end")
	}
	if exists(phone, now.Add(time.Hour)) {
		t.Error("the session is still valid at its end")
	}

	must(s.ExtendSession(ctx, phone, now.Add(3*time.Hour)))
	if !exists(phone, now.Add(2*time.Hour)) {
		t.Error("the session was not extended")
	}

	must(s.CreateSession(ctx, laptop, now, now.Add(time.Hour)))
	must(s.DeleteSession(ctx, phone))
	if exists(phone, now) || !exists(laptop, now) {
		t.Error("DeleteSession() has to remove exactly one session")
	}
	must(s.ExtendSession(ctx, phone, now.Add(time.Hour)))
	if exists(phone, now) {
		t.Error("a removed session came back")
	}

	must(s.DeleteAllSessions(ctx))
	if exists(laptop, now) {
		t.Error("DeleteAllSessions() left a session behind")
	}
}

// TestCreateSession_removes_the_old_sessions checks that the table does not
// grow without bounds.
func TestCreateSession_removes_the_old_sessions(t *testing.T) {
	s, err := OpenMemory()
	if err != nil {
		t.Fatalf("OpenMemory() failed: %v", err)
	}
	defer s.Close()

	ctx := context.Background()
	now := time.Unix(1_800_000_000, 0)
	for i, key := range []string{"old", "new"} {
		at := now.Add(time.Duration(i) * 2 * time.Hour)
		if err := s.CreateSession(ctx, []byte(key), at, at.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM sessions`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("the table holds %d sessions, want 1", count)
	}
}
