package web

import (
	"testing"
	"time"

	"github.com/HeiligerG/EasyPlan/internal/plan"
)

// TestUpcomingPayments checks the next payments of the dashboard.
func TestUpcomingPayments(t *testing.T) {
	app := newTestApp(t, conceptToday)
	accounts := conceptAccounts(t, app)
	createEntry(t, app, plan.Entry{
		AccountID: accounts[0].ID, Name: "Zahnarzt", AmountMinor: 18050,
		StartDate: mustDay(t, "2026-10-02"), Unit: plan.Once, Interval: 1,
	})

	got, err := upcomingPayments(app.accounts(t), app.entries(t), conceptToday)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		name, due string
		soon      bool
	}{
		{"Miete", "heute", true}, {"Zahnarzt", "morgen", true}, {"Krankenkasse", "in 4 Tagen", false},
		{"Internet", "in 14 Tagen", false}, {"Miete", "in 31 Tagen", false},
	}
	if len(got) != len(want) {
		t.Fatalf("the dashboard shows %d payments, want %d", len(got), len(want))
	}
	for i, w := range want {
		if got[i].Name != w.name || got[i].Due != w.due || got[i].Soon != w.soon {
			t.Errorf("the payment %d is %q %q soon=%v, want %+v", i, got[i].Name, got[i].Due, got[i].Soon, w)
		}
	}
	if body := app.get(t, "/").Body.String(); !contains(body, "morgen · Lifestyle") {
		t.Error("the dashboard does not show the next payments")
	}
}

// TestDaysUntil_counts_calendar_days checks the days around the change to
// summer time, one of them has only 23 hours.
func TestDaysUntil_counts_calendar_days(t *testing.T) {
	zurich, err := time.LoadLocation("Europe/Zurich")
	if err != nil {
		t.Skip("no time zone database")
	}
	from := time.Date(2027, time.March, 27, 23, 59, 0, 0, zurich)
	to := time.Date(2027, time.March, 29, 0, 0, 0, 0, time.UTC)
	if got := daysUntil(from, to); got != 2 {
		t.Errorf("daysUntil() = %d, want 2", got)
	}
}
