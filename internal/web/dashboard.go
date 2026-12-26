package web

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/HeiligerG/EasyPlan/internal/store"
)

// reserveDays are the numbers of days the reserve can be shown for.
var reserveDays = []int{7, 30, 60, 90}

// defaultReserveDays is the number of days that is used when the query
// parameter does not name one of the allowed values.
const defaultReserveDays = 30

// dashboardPage serves the dashboard.
//
// The dashboard shows the demand per account and in total, the reserve for
// the selected number of days and the next payment of every account. The
// number of days comes from the query parameter n, an unknown value falls
// back to the default.
//
// The values are calculated live, nothing is stored. A failure of the store
// leads to the error page.
func (s *server) dashboardPage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	today := s.today()

	accounts, err := s.store.ListAccounts(ctx, false)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	entries, err := s.store.ListEntries(ctx)
	if err != nil {
		s.internalError(w, r, err)
		return
	}

	days := parseReserveDays(r.URL.Query().Get("n"))

	upcoming, err := upcomingPayments(accounts, entries, today)
	if err != nil {
		s.internalError(w, r, err)
		return
	}

	s.render(w, http.StatusOK, "dashboard", PageData{
		Title:  "Dashboard",
		Active: "dashboard",
		Data: dashboardData{
			Today:    today,
			Days:     days,
			Options:  reserveDays,
			Summary:  BuildSummary(accounts, entries, today, days),
			Upcoming: upcoming,
		},
	})
}

// dashboardData holds the data of the dashboard page.
type dashboardData struct {
	// Today is the current calendar day in the time zone of the application.
	Today time.Time
	// Days is the number of days the reserve is shown for.
	Days int
	// Options are the numbers of days that can be chosen.
	Options []int
	// Summary holds the values of the accounts and the total.
	Summary Summary
	// Upcoming holds the next payments of all accounts.
	Upcoming []UpcomingPayment
}

// parseReserveDays returns the number of days of the query parameter.
//
// A missing value and a value that is not one of the allowed numbers fall
// back to the default of 30 days. The page answers with the standard
// selection instead of an error.
func parseReserveDays(value string) int {
	if value == "" {
		return defaultReserveDays
	}
	days, err := strconv.Atoi(value)
	if err != nil {
		return defaultReserveDays
	}
	for _, option := range reserveDays {
		if option == days {
			return days
		}
	}
	return defaultReserveDays
}

// upcomingCount is the number of the payments the dashboard shows. The
// timeline shows all of them.
const upcomingCount = 5

// soonDays is the number of days before a payment is marked as soon.
const soonDays = 3

// UpcomingPayment is one of the next payments of the dashboard.
type UpcomingPayment struct {
	TimelineEvent
	// Due is the distance to today in words, as "morgen" or "in 5 Tagen".
	Due string
	// Soon reports whether the payment is due within the next days.
	Soon bool
}

// upcomingPayments returns the next payments of all active accounts.
//
// They are the first payments of the timeline, so both pages always agree. A
// payment that is more than twelve months away is therefore not shown.
func upcomingPayments(accounts []store.Account, entries []store.Entry, today time.Time) ([]UpcomingPayment, error) {
	payments, err := allUpcoming(accounts, entries, today)
	if err != nil {
		return nil, err
	}
	return payments[:min(len(payments), upcomingCount)], nil
}

// PaymentsWithin returns the payments of all active accounts that are due
// from today up to and including the given number of days later.
func PaymentsWithin(accounts []store.Account, entries []store.Entry, today time.Time, days int) ([]UpcomingPayment, error) {
	payments, err := allUpcoming(accounts, entries, today)
	if err != nil {
		return nil, err
	}
	for i, payment := range payments {
		if daysUntil(today, payment.Date) > days {
			return payments[:i], nil
		}
	}
	return payments, nil
}

// allUpcoming returns the payments of the timeline without the months.
func allUpcoming(accounts []store.Account, entries []store.Entry, today time.Time) ([]UpcomingPayment, error) {
	timeline, err := BuildTimeline(accounts, entries, today, 0)
	if err != nil {
		return nil, err
	}
	var upcoming []UpcomingPayment
	for _, month := range timeline.Months {
		for _, event := range month.Events {
			days := daysUntil(today, event.Date)
			upcoming = append(upcoming, UpcomingPayment{TimelineEvent: event, Due: dueText(days), Soon: days <= soonDays})
		}
	}
	return upcoming, nil
}

// daysUntil returns the number of calendar days from one day to another. The
// days are compared in UTC, so a change to summer time does not matter.
func daysUntil(from, to time.Time) int {
	utcDay := func(t time.Time) time.Time {
		year, month, day := t.Date()
		return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	}
	return int(utcDay(to).Sub(utcDay(from)).Hours() / 24)
}

// dueText returns the distance to a payment in words.
func dueText(days int) string {
	switch days {
	case 0:
		return "heute"
	case 1:
		return "morgen"
	}
	return fmt.Sprintf("in %d Tagen", days)
}
