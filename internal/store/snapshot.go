package store

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"
)

const (
	// backupFolder is the folder of the automatic backups. It lies next to
	// the database.
	backupFolder = "backups"

	// dailyPattern matches the names of the daily backups.
	dailyPattern = "easyplan-[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9].db"

	// dailyKept is the number of the daily backups that are kept.
	dailyKept = 7
)

// DailyBackup writes the backup of the day, if there is none yet, and removes
// the oldest ones.
//
// The backups lie on the same disk as the database. They help against a
// mistake and give other programs a complete file to copy, but they do not
// replace a copy on another machine.
func (s *Store) DailyBackup(ctx context.Context, now time.Time) error {
	dir, err := s.backupDir(ctx)
	if err != nil || dir == "" {
		return err
	}
	target := filepath.Join(dir, "easyplan-"+now.Format(time.DateOnly)+".db")
	if _, err := os.Stat(target); err == nil {
		return nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("store: cannot look for the backup: %w", err)
	}
	if err := s.snapshot(ctx, target); err != nil {
		return err
	}

	// The names contain the day, so their order is the order of the days.
	names, err := filepath.Glob(filepath.Join(dir, dailyPattern))
	if err != nil {
		return fmt.Errorf("store: cannot list the backups: %w", err)
	}
	slices.Sort(names)
	for _, name := range names[:max(0, len(names)-dailyKept)] {
		if err := os.Remove(name); err != nil {
			return fmt.Errorf("store: cannot remove an old backup: %w", err)
		}
	}
	return nil
}

// backupBeforeMigration keeps a copy of a database that is about to get a new
// schema. An older version of the program refuses the new schema, so the copy
// is the only way back.
func (s *Store) backupBeforeMigration(ctx context.Context, latest int) error {
	current, err := schemaVersion(ctx, s.db)
	if err != nil {
		return err
	}
	if current == 0 || current >= latest {
		return nil
	}
	dir, err := s.backupDir(ctx)
	if err != nil || dir == "" {
		return err
	}
	return s.snapshot(ctx, filepath.Join(dir, fmt.Sprintf("easyplan-schema-%d.db", current)))
}

// backupDir returns the folder of the automatic backups. It is empty for a
// database in memory.
func (s *Store) backupDir(ctx context.Context) (string, error) {
	var file string
	if err := s.db.QueryRowContext(ctx,
		`SELECT file FROM pragma_database_list WHERE name = 'main'`).Scan(&file); err != nil {
		return "", fmt.Errorf("store: cannot find the file of the database: %w", err)
	}
	if file == "" {
		return "", nil
	}
	return filepath.Join(filepath.Dir(file), backupFolder), nil
}

// snapshot writes a copy of the database to the target.
//
// The copy gets its name when it is complete, so a file with that name is
// always a whole database, also after a crash.
func (s *Store) snapshot(ctx context.Context, target string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return fmt.Errorf("store: cannot create the folder of the backups: %w", err)
	}
	// A crash leaves the unfinished file behind and SQLite does not overwrite
	// a file.
	unfinished := fmt.Sprintf("%s.%d.tmp", target, os.Getpid())
	if err := os.Remove(unfinished); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("store: cannot remove an unfinished backup: %w", err)
	}
	if err := s.VacuumInto(ctx, unfinished); err != nil {
		_ = os.Remove(unfinished)
		return err
	}
	if err := errors.Join(os.Chmod(unfinished, 0o600), os.Rename(unfinished, target)); err != nil {
		_ = os.Remove(unfinished)
		return fmt.Errorf("store: cannot finish the backup: %w", err)
	}
	return nil
}
