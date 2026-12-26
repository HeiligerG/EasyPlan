package web

import (
	"testing"

	"github.com/HeiligerG/EasyPlan/internal/plan"
)

// TestIsFrequent checks the border between a routine and a rare payment.
func TestIsFrequent(t *testing.T) {
	for _, tc := range []struct {
		unit     plan.Unit
		interval int
		want     bool
	}{
		{plan.Week, 1, true}, {plan.Week, 4, true}, {plan.Week, 5, false},
		{plan.Month, 1, true}, {plan.Month, 2, false}, {plan.Year, 1, false}, {plan.Once, 1, false},
	} {
		if got := isFrequent(plan.Entry{Unit: tc.unit, Interval: tc.interval}); got != tc.want {
			t.Errorf("isFrequent(%s, %d) = %v, want %v", tc.unit, tc.interval, got, tc.want)
		}
	}
}
