package store

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func backupNames(t *testing.T, dir string) []string {
	t.Helper()
	items, err := os.ReadDir(filepath.Join(dir, backupFolder))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var names []string
	for _, item := range items {
		names = append(names, item.Name())
	}
	return names
}

// TestDailyBackup_keeps_one_file_per_day_and_a_week checks the rotation.
func TestDailyBackup_keeps_one_file_per_day_and_a_week(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(filepath.Join(dir, "easyplan.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if names := backupNames(t, dir); len(names) != 0 {
		t.Fatalf("a new database leads to the backups %v", names)
	}

	// A file of somebody else must survive the rotation.
	if err := os.Mkdir(filepath.Join(dir, backupFolder), 0o700); err != nil {
		t.Fatal(err)
	}
	foreign := filepath.Join(dir, backupFolder, "easyplan-schema-1.db")
	if err := os.WriteFile(foreign, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	day := time.Date(2026, time.December, 28, 0, 30, 0, 0, time.UTC)
	for range 10 {
		for _, hours := range []time.Duration{0, 5} {
			if err := st.DailyBackup(t.Context(), day.Add(hours*time.Hour)); err != nil {
				t.Fatal(err)
			}
		}
		day = day.AddDate(0, 0, 1)
	}
	names := backupNames(t, dir)
	if len(names) != 8 || names[0] != "easyplan-2026-12-31.db" || names[6] != "easyplan-2027-01-06.db" {
		t.Errorf("the backups are %v, want the last seven days and the foreign file", names)
	}
	restored, err := Open(filepath.Join(dir, backupFolder, names[6]))
	if err != nil {
		t.Fatalf("the backup cannot be opened: %v", err)
	}
	defer restored.Close()
	if accounts, err := restored.ListAccounts(t.Context(), true); err != nil || len(accounts) != 3 {
		t.Errorf("the backup holds %d accounts, %v, want 3", len(accounts), err)
	}
}

// TestOpen_keeps_a_copy_before_a_migration updates a database of version 2.0.
func TestOpen_keeps_a_copy_before_a_migration(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "easyplan.db")
	migrations, err := loadMigrations()
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", fileDSN(path))
	if err != nil {
		t.Fatal(err)
	}
	if err := applyMigrations(context.Background(), db, migrations[:3]); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO entries (account_id, name, amount_minor, start_date, unit) VALUES (1, 'Miete', 200000, '2026-01-01', 'month')`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	for range 2 {
		st, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		entries, err := st.ListEntries(t.Context())
		if err != nil || len(entries) != 1 || entries[0].Name != "Miete" || entries[0].Category != "" {
			t.Errorf("the entries are %+v, %v", entries, err)
		}
		st.Close()
	}

	if names := backupNames(t, dir); len(names) != 1 || names[0] != "easyplan-schema-3.db" {
		t.Fatalf("the backups are %v, want the copy of the schema 3", names)
	}
	old, err := sql.Open("sqlite", fileDSN(filepath.Join(dir, backupFolder, "easyplan-schema-3.db")))
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	version, err := schemaVersion(t.Context(), old)
	var entries int
	if scanErr := old.QueryRow(`SELECT count(*) FROM entries`).Scan(&entries); err != nil || scanErr != nil || version != 3 || entries != 1 {
		t.Errorf("the copy has the schema %d and %d entries, %v, %v", version, entries, err, scanErr)
	}
}
