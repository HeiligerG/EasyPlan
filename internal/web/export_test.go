package web

import (
	"encoding/csv"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/HeiligerG/EasyPlan/internal/plan"
)

// TestEntriesExport checks the file, its order and the special characters.
func TestEntriesExport(t *testing.T) {
	a := newTestApp(t, conceptToday)
	sparen, lifestyle := accountByName(t, a, "Sparen"), accountByName(t, a, "Lifestyle")
	createEntry(t, a, plan.Entry{
		AccountID: sparen.ID, Name: "=1+1", AmountMinor: 1205, Unit: plan.Year, Interval: 2,
		StartDate: mustDay(t, "2026-02-15"), EndsOn: dayPtr(t, "2030-02-15"),
		Category: "Abos", Notes: "Zeile 1\nmit; und \"Zitat\"",
	})
	createEntry(t, a, monthlyEntry(t, lifestyle.ID, "Bücher", 200000, "2026-01-01"))
	if err := a.store.SetAccountActive(t.Context(), sparen.ID, false); err != nil {
		t.Fatal(err)
	}

	rec := a.get(t, "/entries.csv")
	if rec.Code != http.StatusOK {
		t.Fatalf("the status is %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Content-Disposition"); got != `attachment; filename="easyplan-eintraege-20261001.csv"` {
		t.Errorf("the disposition is %q", got)
	}
	body, found := strings.CutPrefix(rec.Body.String(), "\ufeff")
	if !found {
		t.Error("the byte order mark is missing")
	}

	reader := csv.NewReader(strings.NewReader(body))
	reader.Comma = ';'
	rows, err := reader.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"Konto", "Konto aktiv", "Name", "Kategorie", "Betrag CHF", "Rhythmus", "Start", "Ende", "Notiz"},
		{"Lifestyle", "ja", "Bücher", "", "2000.00", "monatlich", "2026-01-01", "", ""},
		{"Sparen", "nein", "'=1+1", "Abos", "12.05", "alle 2 Jahre", "2026-02-15", "2030-02-15", "Zeile 1\nmit; und \"Zitat\""},
	}
	if !slices.EqualFunc(rows, want, slices.Equal[[]string]) {
		t.Errorf("the rows are\n%q\nwant\n%q", rows, want)
	}
}
