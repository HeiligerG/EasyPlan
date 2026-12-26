package notify

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/HeiligerG/EasyPlan/internal/plan"
	"github.com/HeiligerG/EasyPlan/internal/store"
)

// fakeSender collects the messages. A quiet one starts with "quiet ".
type fakeSender struct {
	messages []string
	tries    int
	err      error
}

func (f *fakeSender) Send(_ context.Context, message Message) error {
	f.tries++
	if f.err != nil {
		return f.err
	}
	text := message.Title + "\n" + message.Text
	if message.Quiet {
		text = "quiet " + text
	}
	f.messages = append(f.messages, text)
	return nil
}

// setup returns a reminder with a database in memory and a clock that the
// test moves. The clock starts on Monday, the 28th of december 2026, at nine.
func setup(t *testing.T) (*Reminder, *fakeSender, *time.Time) {
	t.Helper()
	zurich, err := time.LoadLocation("Europe/Zurich")
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.OpenMemory()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })

	now := time.Date(2026, time.December, 28, 9, 0, 0, 0, zurich)
	sender := &fakeSender{}
	return &Reminder{
		Store: st, Sender: sender, Now: func() time.Time { return now }, Location: zurich,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}, sender, &now
}

func add(t *testing.T, r *Reminder, name, start string, amount int64, unit plan.Unit, interval int) {
	t.Helper()
	day, err := plan.ParseDate(start)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Store.(*store.Store).CreateEntry(t.Context(), plan.Entry{
		AccountID: 1, Name: name, AmountMinor: amount, StartDate: day, Unit: unit, Interval: interval, Notes: "secret note",
	}); err != nil {
		t.Fatal(err)
	}
}

func check(t *testing.T, r *Reminder) {
	t.Helper()
	if err := r.check(t.Context()); err != nil {
		t.Fatalf("check() failed: %v", err)
	}
}

func expect(t *testing.T, sender *fakeSender, want ...string) {
	t.Helper()
	if !slices.Equal(sender.messages, want) {
		t.Fatalf("the messages are\n%q\nwant\n%q", sender.messages, want)
	}
}

// TestReminder_a_month_of_messages walks through five weeks with checks every
// quarter of an hour and expects every message exactly once.
func TestReminder_a_month_of_messages(t *testing.T) {
	r, sender, now := setup(t)
	add(t, r, "Miete", "2026-01-01", 200000, plan.Month, 1)
	add(t, r, "Putzhilfe", "2027-01-08", 9000, plan.Week, 2)
	add(t, r, "Serafe", "2026-01-13", 33500, plan.Year, 1)
	add(t, r, "Zahnarzt", "2027-01-17", 18050, plan.Once, 1)

	for end := now.AddDate(0, 0, 35); now.Before(end); *now = now.Add(checkInterval) {
		before := len(sender.messages)
		check(t, r)
		if len(sender.messages) > before && (now.Hour() != sendHour || now.Minute() != 0) {
			t.Errorf("a message at %v, want nine o'clock", now)
		}
	}
	expect(t, sender,
		// Sunday, 3rd: the rent of the 1st is over, only the week counts.
		"quiet Nächste 7 Tage: CHF 90\nPutzhilfe: CHF 90, in 5 Tagen (Fr 08.01.)",
		// Wednesday, 6th: a yearly payment, a week before.
		"Bald fällig: CHF 335\nSerafe: CHF 335, in 7 Tagen (Mi 13.01.)",
		// Sunday, 10th: one message holds the overview and the news.
		"Nächste 7 Tage: CHF 516\nSerafe: CHF 335, in 3 Tagen (Mi 13.01.)\nZahnarzt: CHF 181, in 7 Tagen (So 17.01.)",
		"quiet Nächste 7 Tage: CHF 90\nPutzhilfe: CHF 90, in 5 Tagen (Fr 22.01.)",
		// Sunday, 24th: nothing is due until the 31st, so there is no message.
		"quiet Nächste 7 Tage: CHF 2'090\nMiete: CHF 2'000, morgen (Mo 01.02.)\nPutzhilfe: CHF 90, in 5 Tagen (Fr 05.02.)",
	)
}

// TestReminder_catches_up checks a server that was off for some days.
func TestReminder_catches_up(t *testing.T) {
	r, sender, now := setup(t)
	add(t, r, "Serafe", "2026-01-06", 33500, plan.Year, 1)
	check(t, r)
	expect(t, sender)
	*now = now.AddDate(0, 0, 4).Add(9 * time.Hour)
	check(t, r)
	expect(t, sender, "Bald fällig: CHF 335\nSerafe: CHF 335, in 5 Tagen (Mi 06.01.)")
}

// TestReminder_ignores_deactivated_accounts checks that the reminders follow
// the timeline.
func TestReminder_ignores_deactivated_accounts(t *testing.T) {
	r, sender, _ := setup(t)
	add(t, r, "Serafe", "2026-12-30", 33500, plan.Year, 1)
	if err := r.Store.(*store.Store).SetAccountActive(t.Context(), 1, false); err != nil {
		t.Fatal(err)
	}
	check(t, r)
	expect(t, sender)
}

// TestReminder_tries_again checks both kinds of a failure.
func TestReminder_tries_again(t *testing.T) {
	r, sender, now := setup(t)
	add(t, r, "Serafe", "2026-12-30", 33500, plan.Year, 1)

	// A failure of the network is tried again with the next check.
	sender.err = errors.New("no network")
	for range 2 {
		if err := r.check(t.Context()); err == nil {
			t.Fatal("check() hides the failure")
		}
	}
	if sender.tries != 2 {
		t.Fatalf("%d tries, want 2", sender.tries)
	}

	// A refused message waits for the next day and is not lost.
	sender.err = fmt.Errorf("%w: wrong key", ErrRejected)
	if err := r.check(t.Context()); err == nil {
		t.Fatal("check() hides the failure")
	}
	sender.err = nil
	check(t, r)
	if sender.tries != 3 {
		t.Fatalf("%d tries, want 3", sender.tries)
	}
	*now = now.AddDate(0, 0, 1)
	check(t, r)
	expect(t, sender, "Bald fällig: CHF 335\nSerafe: CHF 335, morgen (Mi 30.12.)")
}

// TestReminder_keeps_the_limit_of_the_message checks many long names.
func TestReminder_keeps_the_limit_of_the_message(t *testing.T) {
	r, sender, _ := setup(t)
	for range 20 {
		add(t, r, strings.Repeat("ü", 100), "2026-12-30", 10000, plan.Once, 1)
	}
	check(t, r)
	if len(sender.messages) != 1 {
		t.Fatalf("%d messages, want 1", len(sender.messages))
	}
	title, text, _ := strings.Cut(sender.messages[0], "\n")
	if title != "Bald fällig: CHF 2'000" || utf8.RuneCountInString(text) > maxMessage || !strings.HasSuffix(text, " weitere") {
		t.Errorf("the message is %q: %q", title, text)
	}
}

// TestPushover_Send checks the request and the reading of the answers.
func TestPushover_Send(t *testing.T) {
	tests := map[string]struct {
		status                int
		body                  string
		wantErr, wantRejected bool
	}{
		"accepted":     {status: 200, body: `{"status":1}`},
		"wrong key":    {status: 400, body: `{"status":0,"errors":["user identifier is invalid"]}`, wantErr: true, wantRejected: true},
		"server error": {status: 503, body: "oops", wantErr: true},
		"redirect":     {status: 307, wantErr: true},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				calls++
				for key, want := range map[string]string{"token": "app-key", "user": "user-key", "title": "T", "message": "ä & b", "priority": "-1"} {
					if got := req.PostFormValue(key); got != want {
						t.Errorf("%s is %q, want %q", key, got, want)
					}
				}
				w.Header().Set("Location", "/elsewhere")
				w.WriteHeader(tc.status)
				io.WriteString(w, tc.body)
			}))
			defer server.Close()

			err := Pushover{Token: "app-key", User: "user-key", url: server.URL}.Send(t.Context(), Message{Title: "T", Text: "ä & b", Quiet: true})
			if (err != nil) != tc.wantErr || errors.Is(err, ErrRejected) != tc.wantRejected {
				t.Errorf("Send() = %v", err)
			}
			if err != nil && strings.Contains(err.Error(), "-key") {
				t.Errorf("the error shows a key: %v", err)
			}
			if calls != 1 {
				t.Errorf("%d requests, want 1", calls)
			}
		})
	}
}

// TestReminder_Run_stops checks that the loop ends with its context.
func TestReminder_Run_stops(t *testing.T) {
	r, _, _ := setup(t)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { r.Run(ctx); close(done) }()
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run() does not stop")
	}
}
