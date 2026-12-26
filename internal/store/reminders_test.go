package store

import (
	"context"
	"testing"
	"time"
)

// TestRemindedUntil checks that the day is empty at first and replaced later.
func TestRemindedUntil(t *testing.T) {
	st, err := OpenMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()

	if day, err := st.RemindedUntil(ctx); err != nil || !day.IsZero() {
		t.Fatalf("a new database returns %v, %v, want the zero time", day, err)
	}
	for _, want := range []time.Time{
		time.Date(2026, time.December, 31, 0, 0, 0, 0, time.UTC),
		time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC),
	} {
		if err := st.SetRemindedUntil(ctx, want); err != nil {
			t.Fatal(err)
		}
		if day, err := st.RemindedUntil(ctx); err != nil || !day.Equal(want) {
			t.Errorf("RemindedUntil() = %v, %v, want %v", day, err, want)
		}
	}
}
