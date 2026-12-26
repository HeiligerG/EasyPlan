package web

import (
	"cmp"
	"slices"
	"strings"

	"github.com/HeiligerG/EasyPlan/internal/store"
)

// categoryColors is the number of colours the stylesheet has for categories.
// The categories beyond that are shown in grey.
const categoryColors = 8

// Category is a category with the number of its colour.
type Category struct {
	Name string
	// Color is the number of the colour from 1 to categoryColors. 0 is grey.
	Color int
}

// Categories returns the categories in use, in the order in which they
// appeared first.
//
// The colours follow that order. A new category therefore never changes the
// colour of the others, and nothing about the colours has to be stored.
func Categories(entries []store.Entry) []Category {
	byID := slices.Clone(entries)
	slices.SortFunc(byID, func(a, b store.Entry) int { return cmp.Compare(a.ID, b.ID) })

	var categories []Category
	for _, entry := range byID {
		if entry.Category == "" || slices.ContainsFunc(categories, func(c Category) bool { return c.Name == entry.Category }) {
			continue
		}
		category := Category{Name: entry.Category}
		if len(categories) < categoryColors {
			category.Color = len(categories) + 1
		}
		categories = append(categories, category)
	}
	return categories
}

// categoryOf returns the category of an entry with its colour, or the zero
// value for an entry without one.
func categoryOf(categories []Category, entry store.Entry) Category {
	for _, category := range categories {
		if category.Name == entry.Category {
			return category
		}
	}
	return Category{}
}

// cleanCategory removes the spaces that nobody sees.
func cleanCategory(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

// matchCategory returns the spelling another entry already uses, so "abos" does
// not become a second category next to "Abos". The entry with the given
// identifier does not count, its own spelling can be changed.
func matchCategory(name string, entries []store.Entry, id int64) string {
	for _, entry := range entries {
		if entry.ID != id && strings.EqualFold(entry.Category, name) {
			return entry.Category
		}
	}
	return name
}
