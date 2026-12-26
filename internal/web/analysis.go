package web

import (
	"cmp"
	"math"
	"net/http"
	"slices"
	"time"

	"github.com/HeiligerG/EasyPlan/internal/plan"
	"github.com/HeiligerG/EasyPlan/internal/store"
)

// analysisMonths is the number of the months in the outlook.
const analysisMonths = 12

// Analysis holds the values of the page of the analysis.
type Analysis struct {
	// Today is the day of the calculation.
	Today time.Time
	// Total is the cost of all recurring entries.
	Total Cost
	// Groups holds one group per category, the most expensive one first. The
	// entries without a category stand at the end.
	Groups []AnalysisGroup
	// HasCategories reports whether any entry has a category.
	HasCategories bool
	// Months holds the payments of the next full months.
	Months []AnalysisMonth
	// Highest and Lowest are the months with the highest and the lowest sum.
	Highest, Lowest AnalysisMonth
}

// Cost is the average cost of recurring entries in Rappen. It is not rounded.
type Cost struct {
	Month float64
	Year  float64
}

// AnalysisGroup holds the recurring entries of one category.
type AnalysisGroup struct {
	Category
	Cost
	// Share is the part of the total in percent.
	Share int
	// Bar is the length of the bar in percent of the longest one. The entries
	// without a category have none: they often hold the most money and would
	// make the other bars too short to compare.
	Bar int
	// Entries are the entries, the most expensive one first.
	Entries []AnalysisEntry
}

// AnalysisEntry is one entry of a category.
type AnalysisEntry struct {
	ID     int64
	Name   string
	Rhythm string
	Cost
}

// AnalysisMonth holds the sum of the payments of a month in Rappen.
type AnalysisMonth struct {
	Title string
	Sum   int64
	// Bar is the length of the bar in percent of the longest one.
	Bar int
}

// analysisPage shows where the money goes.
func (s *server) analysisPage(w http.ResponseWriter, r *http.Request) {
	entries, err := s.store.ListEntries(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	s.render(w, http.StatusOK, "analysis", PageData{
		Title:  "Analyse",
		Active: "analysis",
		Data:   BuildAnalysis(entries, s.today()),
	})
}

// BuildAnalysis calculates the page of the analysis.
//
// The same entries count as on the dashboard. A single payment has no cost per
// month, so it only appears in the months.
func BuildAnalysis(entries []store.Entry, today time.Time) Analysis {
	active := ActiveEntries(entries, today)
	analysis := Analysis{Today: today, Total: costOf(active)}

	// The colours come from all entries, so they are the same as in the list.
	categories := Categories(entries)
	grouped := make(map[string][]store.Entry)
	for _, entry := range active {
		if entry.Unit != plan.Once {
			grouped[entry.Category] = append(grouped[entry.Category], entry)
		}
	}
	for name, members := range grouped {
		group := AnalysisGroup{Category: categoryOf(categories, members[0]), Cost: costOf(members)}
		group.Share = percent(group.Year, analysis.Total.Year)
		for _, entry := range members {
			group.Entries = append(group.Entries, AnalysisEntry{
				ID: entry.ID, Name: entry.Name, Rhythm: RhythmText(entry.Entry), Cost: costOf([]store.Entry{entry}),
			})
		}
		slices.SortFunc(group.Entries, func(a, b AnalysisEntry) int {
			return cmp.Or(cmp.Compare(b.Year, a.Year), cmp.Compare(a.ID, b.ID))
		})
		analysis.Groups = append(analysis.Groups, group)
		analysis.HasCategories = analysis.HasCategories || name != ""
	}
	slices.SortFunc(analysis.Groups, func(a, b AnalysisGroup) int {
		if (a.Name == "") != (b.Name == "") {
			return cmp.Compare(b.Name, a.Name)
		}
		return cmp.Or(cmp.Compare(b.Year, a.Year), cmp.Compare(a.Name, b.Name))
	})
	longest := 0.0
	for _, group := range analysis.Groups {
		if group.Name != "" {
			longest = max(longest, group.Year)
		}
	}
	for i, group := range analysis.Groups {
		if group.Name != "" {
			analysis.Groups[i].Bar = percent(group.Year, longest)
		}
	}

	analysis.Months = paymentMonths(active, today)
	analysis.Highest, analysis.Lowest = analysis.Months[0], analysis.Months[0]
	for _, month := range analysis.Months {
		if month.Sum > analysis.Highest.Sum {
			analysis.Highest = month
		}
		if month.Sum < analysis.Lowest.Sum {
			analysis.Lowest = month
		}
	}
	return analysis
}

// paymentMonths returns the sums of the payments of the next full months. The
// current month is left out: a part of it is over, so its sum would mislead.
func paymentMonths(active []store.Entry, today time.Time) []AnalysisMonth {
	year, month, _ := today.Date()
	first := time.Date(year, month+1, 1, 0, 0, 0, 0, today.Location())

	months := make([]AnalysisMonth, analysisMonths)
	var longest int64
	for i := range months {
		from := first.AddDate(0, i, 0)
		months[i].Title = monthTitle(from.Year(), from.Month())
		for _, event := range plan.Timeline(planEntries(active), from, from.AddDate(0, 1, 0)) {
			months[i].Sum += event.Entry.AmountMinor
		}
		longest = max(longest, months[i].Sum)
	}
	for i := range months {
		months[i].Bar = percent(float64(months[i].Sum), float64(longest))
	}
	return months
}

// costOf returns the average cost of the entries.
func costOf(entries []store.Entry) Cost {
	month := plan.Totals(planEntries(entries)).Month
	return Cost{Month: month, Year: month * 12}
}

// percent returns the part in whole percent. A total of zero gives zero.
func percent(part, total float64) int {
	if total == 0 {
		return 0
	}
	return int(math.Round(part / total * 100))
}
