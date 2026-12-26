package notify

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/HeiligerG/EasyPlan/internal/plan"
	"github.com/HeiligerG/EasyPlan/internal/store"
	"github.com/HeiligerG/EasyPlan/internal/web"
)

const (
	// leadDays is the number of days between the reminder and the payment. It
	// is a week, so the overview of a Sunday reaches to the next one.
	leadDays = 7

	// overviewDay is the day of the overview of the coming week.
	overviewDay = time.Sunday

	// sendHour is the hour of the day from which reminders are sent.
	sendHour = 9

	// checkInterval is the time between two checks. It is also the time
	// after which a failed message is tried again.
	checkInterval = 15 * time.Minute
)

// Store is the part of the persistence that the reminders use.
type Store interface {
	ListAccounts(ctx context.Context, includeInactive bool) ([]store.Account, error)
	ListEntries(ctx context.Context) ([]store.Entry, error)
	RemindedUntil(ctx context.Context) (time.Time, error)
	SetRemindedUntil(ctx context.Context, day time.Time) error
}

// Sender delivers a message.
type Sender interface {
	Send(ctx context.Context, message Message) error
}

// Reminder reports the coming payments without getting on the nerves.
//
// A rare payment, as a yearly or a single one, is easily forgotten: it is
// reported once, a week before. A payment of every month is no news, it only
// appears in the quiet overview on Sunday. There is at most one message a day
// and none when nothing is due.
type Reminder struct {
	Store    Store
	Sender   Sender
	Now      func() time.Time
	Location *time.Location
	Logger   *slog.Logger

	// rejectedOn is the day of a message that was refused. The same message
	// would be refused again, so the next try waits for the next day.
	rejectedOn string
}

// Run checks for reminders until the context is done.
//
// The regular check compares days instead of waiting for a point in time, so
// a server that was off or asleep in the morning catches up.
func (r *Reminder) Run(ctx context.Context) {
	ticker := time.NewTicker(checkInterval)
	defer ticker.Stop()
	for {
		if err := r.check(ctx); err != nil && ctx.Err() == nil {
			r.Logger.Error("cannot send the reminder", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// check sends the message of the day, if there is one and it was not sent yet.
//
// The state is stored after the message was sent. If that fails, the message
// comes twice, which is better than not at all.
func (r *Reminder) check(ctx context.Context) error {
	now := r.Now().In(r.Location)
	today := plan.FormatDate(now)
	if now.Hour() < sendHour || r.rejectedOn == today {
		return nil
	}

	until, err := r.Store.RemindedUntil(ctx)
	if err != nil {
		return err
	}
	reported := plan.FormatDate(until)
	target := now.AddDate(0, 0, leadDays)
	if !until.IsZero() && reported >= plan.FormatDate(target) {
		return nil
	}

	accounts, err := r.Store.ListAccounts(ctx, true)
	if err != nil {
		return err
	}
	entries, err := r.Store.ListEntries(ctx)
	if err != nil {
		return err
	}
	due, err := web.PaymentsWithin(accounts, entries, now, leadDays)
	if err != nil {
		return err
	}

	overview := now.Weekday() == overviewDay
	quiet := true
	var selected []web.UpcomingPayment
	for _, payment := range due {
		day := plan.FormatDate(payment.Date)
		news := !payment.Frequent && (until.IsZero() || day > reported)
		// A payment of today was part of the overview a week ago.
		if news || overview && day > today {
			selected = append(selected, payment)
		}
		if news {
			quiet = false
		}
	}
	if len(selected) > 0 {
		message := newMessage(selected, overview)
		message.Quiet = quiet
		if err := r.Sender.Send(ctx, message); err != nil {
			if errors.Is(err, ErrRejected) {
				r.rejectedOn = today
			}
			return err
		}
		r.Logger.Info("reminder sent", "payments", len(selected))
	}
	return r.Store.SetRemindedUntil(ctx, target)
}

// newMessage returns the message with the sum and one line per payment.
//
// The message leaves the notes and the accounts away: it passes a foreign
// server and appears on the lock screen.
func newMessage(payments []web.UpcomingPayment, overview bool) Message {
	var sum int64
	for _, payment := range payments {
		sum += payment.Amount
	}
	title := "Bald fällig"
	if overview {
		title = "Nächste 7 Tage"
	}
	title += ": CHF " + web.FormatMoney(sum)

	// The room for the last line, "… und 1000 weitere".
	const reserve = 30
	var out strings.Builder
	length := 0
	for i, payment := range payments {
		line := fmt.Sprintf("%s: CHF %s, %s (%s)\n",
			payment.Name, web.FormatMoney(payment.Amount), payment.Due, payment.DateText)
		length += utf8.RuneCountInString(line)
		if length > maxMessage-reserve {
			fmt.Fprintf(&out, "… und %d weitere", len(payments)-i)
			break
		}
		out.WriteString(line)
	}
	return Message{Title: title, Text: strings.TrimSpace(out.String())}
}
