package web

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/HeiligerG/EasyPlan/internal/store"
)

// entriesExport sends all entries as a CSV file.
//
// The export only reads a few rows, so a GET is fine, unlike for the backup.
func (s *server) entriesExport(w http.ResponseWriter, r *http.Request) {
	accounts, err := s.store.ListAccounts(r.Context(), true)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	entries, err := s.store.ListEntries(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}

	// The file is complete before the answer starts, so a failure never
	// leads to half a file.
	var buffer bytes.Buffer
	if err := writeCSV(&buffer, accounts, entries); err != nil {
		s.internalError(w, r, err)
		return
	}

	name := "easyplan-eintraege-" + s.today().Format("20060102") + ".csv"
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	w.Header().Set("Cache-Control", "no-store")
	if _, err := buffer.WriteTo(w); err != nil {
		s.logger.Error("cannot write the export", "error", err)
	}
}

// writeCSV writes the entries in the order of the list.
//
// The byte order mark and the semicolon let Excel with Swiss settings open the
// file with a double click. The dates are written as YYYY-MM-DD and the
// amounts with two decimals, so other programs can read them as well.
func writeCSV(w io.Writer, accounts []store.Account, entries []store.Entry) error {
	if _, err := io.WriteString(w, "\ufeff"); err != nil {
		return err
	}
	out := csv.NewWriter(w)
	out.Comma = ';'
	out.UseCRLF = true

	grouped := make(map[int64][]store.Entry, len(accounts))
	for _, entry := range entries {
		grouped[entry.AccountID] = append(grouped[entry.AccountID], entry)
	}

	rows := [][]string{{"Konto", "Konto aktiv", "Name", "Kategorie", "Betrag CHF", "Rhythmus", "Start", "Ende", "Notiz"}}
	for _, account := range accounts {
		active := "ja"
		if !account.IsActive {
			active = "nein"
		}
		for _, entry := range grouped[account.ID] {
			end := ""
			if entry.EndsOn != nil {
				end = FormatISODate(*entry.EndsOn)
			}
			rows = append(rows, []string{
				csvText(account.Name),
				active,
				csvText(entry.Name),
				csvText(entry.Category),
				fmt.Sprintf("%d.%02d", entry.AmountMinor/100, entry.AmountMinor%100),
				RhythmText(entry.Entry),
				FormatISODate(entry.StartDate),
				end,
				csvText(entry.Notes),
			})
		}
	}
	return out.WriteAll(rows)
}

// csvText keeps a spreadsheet from running a text as a formula. The leading
// apostrophe marks the cell as text.
func csvText(value string) string {
	if value != "" && strings.ContainsRune("=+-@\t\r", rune(value[0])) {
		return "'" + value
	}
	return value
}
