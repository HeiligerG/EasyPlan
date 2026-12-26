package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/HeiligerG/EasyPlan/internal/plan"
	"github.com/HeiligerG/EasyPlan/internal/store"
)

func categorized(entry store.Entry, category string) store.Entry {
	entry.Category = category
	return entry
}

// TestCategories_keep_their_colours checks that the colours follow the first
// use and that they are never used twice.
func TestCategories_keep_their_colours(t *testing.T) {
	var entries []store.Entry
	for i, name := range []string{"Abos", "", "Wohnen", "Abos", "C", "D", "E", "F", "G", "H", "I"} {
		entries = append(entries, categorized(storeEntry(t, int64(i+1), 1, name, 100, "2026-01-01", plan.Month, 1), name))
	}
	// The order of the list must not matter.
	entries[0], entries[4] = entries[4], entries[0]

	got := Categories(entries)
	want := []Category{{"Abos", 1}, {"Wohnen", 2}, {"C", 3}, {"D", 4}, {"E", 5}, {"F", 6}, {"G", 7}, {"H", 8}, {"I", 0}}
	if len(got) != len(want) {
		t.Fatalf("the categories are %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("category %d is %v, want %v", i, got[i], want[i])
		}
	}
}

// TestBuildAnalysis checks the groups and the months.
func TestBuildAnalysis(t *testing.T) {
	inactive := categorized(storeEntry(t, 6, 2, "Alt", 99900, "2026-01-01", plan.Month, 1), "Abos")
	inactive.AccountActive = false
	entries := []store.Entry{
		storeEntry(t, 1, 1, "Miete", 200000, "2026-01-01", plan.Month, 1),
		categorized(storeEntry(t, 2, 1, "Musik", 1500, "2026-01-10", plan.Month, 1), "Abos"),
		categorized(storeEntry(t, 3, 1, "Speicher", 12000, "2026-11-20", plan.Year, 1), "Abos"),
		categorized(storeEntry(t, 4, 1, "Auto", 120000, "2026-02-15", plan.Year, 1), "Auto"),
		categorized(storeEntry(t, 5, 1, "Zahnarzt", 50000, "2026-12-01", plan.Once, 1), "Gesundheit"),
		inactive,
	}
	got := BuildAnalysis(entries, conceptToday)

	var summary []string
	for _, group := range got.Groups {
		line := group.Name + " " + FormatAmount(group.Month) + " " + FormatAmount(group.Year)
		for _, entry := range group.Entries {
			line += " " + entry.Name
		}
		summary = append(summary, line)
	}
	want := "Auto 100 1'200 Auto|Abos 25 300 Musik Speicher| 2'000 24'000 Miete"
	if joined := strings.Join(summary, "|"); joined != want {
		t.Errorf("the groups are %q, want %q", joined, want)
	}
	if got.Groups[0].Bar != 100 || got.Groups[1].Bar != 25 || got.Groups[2].Bar != 0 || got.Groups[2].Share != 94 {
		t.Errorf("the bars and shares are wrong: %+v", got.Groups)
	}
	if got.Groups[0].Color != 2 || got.Groups[2].Color != 0 {
		t.Errorf("the colours are %d and %d, want 2 and 0", got.Groups[0].Color, got.Groups[2].Color)
	}

	if len(got.Months) != 12 || got.Months[0].Title != "November 2026" || got.Months[11].Title != "Oktober 2027" {
		t.Fatalf("the months are %+v", got.Months)
	}
	// November: rent, music and storage. December: rent, music and the dentist.
	if got.Months[0].Sum != 213500 || got.Months[1].Sum != 251500 {
		t.Errorf("the sums are %d and %d", got.Months[0].Sum, got.Months[1].Sum)
	}
	if got.Highest.Title != "Februar 2027" || got.Lowest.Title != "Januar 2027" {
		t.Errorf("the highest month is %q, the lowest %q", got.Highest.Title, got.Lowest.Title)
	}
}

// TestTheCategory_goes_from_the_form_to_the_pages follows a category.
func TestTheCategory_goes_from_the_form_to_the_pages(t *testing.T) {
	a := newTestApp(t, conceptToday)
	post := func(target, name, category string) int {
		return a.postForm(t, target, url.Values{
			"account_id": {"1"}, "name": {name}, "amount": {"15"}, "start_date": {"2026-01-01"},
			"unit": {"month"}, "interval": {"1"}, "category": {category},
		}).Code
	}
	if code := post("/entries", "Musik", "  Meine   Abos "); code != http.StatusSeeOther {
		t.Fatalf("the status is %d", code)
	}
	if code := post("/entries", "Video", "meine abos"); code != http.StatusSeeOther {
		t.Fatalf("the status is %d", code)
	}
	for _, entry := range a.entries(t) {
		if entry.Category != "Meine Abos" {
			t.Errorf("the category of %s is %q, want the first spelling", entry.Name, entry.Category)
		}
	}
	if code := post("/entries", "Lang", strings.Repeat("ü", 31)); code != http.StatusUnprocessableEntity {
		t.Errorf("a long category leads to the status %d, want 422", code)
	}

	for target, want := range map[string]string{
		"/entries":     `<span class="category category--1">Meine Abos</span>`,
		"/entries/new": `<option value="Meine Abos">`,
		"/entries/1":   `name="category" type="text" value="Meine Abos"`,
		"/analysis":    `<span class="category category--1">Meine Abos</span>`,
	} {
		if rec := a.get(t, target); rec.Code != http.StatusOK || !contains(rec.Body.String(), want) {
			t.Errorf("GET %s answers with %d and without %q", target, rec.Code, want)
		}
	}

	// An update replaces the category and can remove it.
	if code := post("/entries/1", "Musik", ""); code != http.StatusSeeOther {
		t.Fatalf("the status is %d", code)
	}
	if entries := a.entries(t); entries[0].Category != "" || entries[1].Category != "Meine Abos" {
		t.Errorf("the categories are %q and %q", entries[0].Category, entries[1].Category)
	}
}

// TestTheAnalysis_without_entries shows a hint instead of zeros.
func TestTheAnalysis_without_entries(t *testing.T) {
	a := newTestApp(t, conceptToday)
	if body := a.get(t, "/analysis").Body.String(); !contains(body, "keine wiederkehrenden Einträge") {
		t.Error("the hint is missing")
	}
}
