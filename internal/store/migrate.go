// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
)

// migration is one numbered schema step.
type migration struct {
	name    string
	sql     string
	version int
}

// compactShare is the share of free pages at which compact rewrites the database, where 4 means one
// page in four.
const compactShare = 4

var (
	// ErrNewerSchema is returned when the database was written by a newer gofi.
	ErrNewerSchema = errors.New("database was created by a newer gofi")
	// errBadMigration is returned for a migration set that is not numbered 1, 2, 3, and so on.
	errBadMigration = errors.New("invalid migration set")
)

// apply runs steps in order, each in its own transaction that also bumps PRAGMA user_version.
//
// Parameters:
//   - ctx: cancellation for the transactions.
//   - steps: the migrations not yet applied, in version order.
//
// Returns:
//   - error: the first step that failed.
func (s *Store) apply(ctx context.Context, steps []migration) error {
	for _, step := range steps {
		err := s.Write(ctx, func(tx *sql.Tx) error {
			_, execErr := tx.ExecContext(ctx, step.sql)
			if execErr != nil {
				return fmt.Errorf("apply %s: %w", step.name, execErr)
			}

			// PRAGMA does not accept bound parameters. version is an int from a file name.
			_, execErr = tx.ExecContext(ctx, "PRAGMA user_version = "+strconv.Itoa(step.version))
			if execErr != nil {
				return fmt.Errorf("apply %s: %w", step.name, execErr)
			}

			return nil
		})
		if err != nil {
			return fmt.Errorf("migrate database: %w", err)
		}
	}

	return nil
}

// compact rewrites the database with VACUUM when at least a quarter of its pages are free, such as
// after a migration deleted most of its rows.
//
// Then it checkpoints the log so the file shrinks at once. It runs on the writer outside any
// transaction, before the read pool opens. The backup a migration takes still has the rows it
// deleted.
//
// Parameters:
//   - ctx: bounds the checks and the rewrite.
//
// Returns:
//   - error: the check, rewrite, or checkpoint failure.
func (s *Store) compact(ctx context.Context) error {
	var free, total int64

	err := s.writer.QueryRowContext(ctx, "PRAGMA freelist_count").Scan(&free)
	if err != nil {
		return fmt.Errorf("compact database: %w", err)
	}

	err = s.writer.QueryRowContext(ctx, "PRAGMA page_count").Scan(&total)
	if err != nil {
		return fmt.Errorf("compact database: %w", err)
	}

	if !mostlyFree(free, total) {
		return nil
	}

	_, err = s.writer.ExecContext(ctx, "VACUUM")
	if err != nil {
		return fmt.Errorf("compact database: %w", err)
	}

	_, err = s.writer.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)")
	if err != nil {
		return fmt.Errorf("compact database: %w", err)
	}

	return nil
}

// migrate brings the schema to the latest version. Each step runs in its own transaction and
// bumps PRAGMA user_version. An existing database is backed up next to itself first.
//
// Parameters:
//   - ctx: bounds the migration.
//   - migrations: the migration files.
//
// Returns:
//   - error: [ErrNewerSchema] for a database a newer gofi wrote, or the failure to read, back up,
//     or migrate it.
func (s *Store) migrate(ctx context.Context, migrations fs.FS) error {
	steps, err := loadMigrations(migrations)
	if err != nil {
		return err
	}

	current, err := schemaVersion(ctx, s.writer)
	if err != nil {
		return err
	}

	latest := len(steps)

	switch {
	case current > latest:
		return fmt.Errorf("%w: schema %d, this gofi knows %d", ErrNewerSchema, current, latest)
	case current == latest:
		return nil
	case current > 0:
		backup := fmt.Sprintf(
			"%s.v%d-%s.bak",
			s.path,
			current,
			time.Now().UTC().Format("20060102T150405"),
		)

		err = s.Backup(ctx, backup)
		if err != nil {
			return fmt.Errorf("migrate database: %w", err)
		}
	default:
	}

	return s.apply(ctx, steps[current:])
}

// loadMigrations reads files named NNNN_description.sql and checks they are numbered from 1
// without gaps.
//
// Parameters:
//   - migrations: the migration files.
//
// Returns:
//   - []migration: the migrations, in version order.
//   - error: the failure to read a file, or a bad or missing number.
func loadMigrations(migrations fs.FS) ([]migration, error) {
	names, err := fs.Glob(migrations, "*.sql")
	if err != nil {
		return nil, fmt.Errorf("load migrations: %w", err)
	}

	steps := make([]migration, 0, len(names))

	for _, name := range names {
		prefix, _, ok := strings.Cut(path.Base(name), "_")
		if !ok {
			return nil, fmt.Errorf("%w: %s has no number prefix", errBadMigration, name)
		}

		version, err := strconv.Atoi(prefix)
		if err != nil {
			return nil, fmt.Errorf("%w: %s has no number prefix", errBadMigration, name)
		}

		body, err := fs.ReadFile(migrations, name)
		if err != nil {
			return nil, fmt.Errorf("load migrations: %w", err)
		}

		steps = append(steps, migration{name: name, sql: string(body), version: version})
	}

	slices.SortFunc(steps, func(a, b migration) int { return a.version - b.version })

	for i, step := range steps {
		if step.version != i+1 {
			return nil, fmt.Errorf("%w: expected %d, found %s", errBadMigration, i+1, step.name)
		}
	}

	return steps, nil
}

// schemaVersion returns the schema version recorded in a database.
//
// Parameters:
//   - ctx: bounds the read.
//   - db: the database.
//
// Returns:
//   - int: the version, or 0 for a database without a schema.
//   - error: the read failure.
func schemaVersion(ctx context.Context, db *sql.DB) (int, error) {
	var version int

	err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version)
	if err != nil {
		return 0, fmt.Errorf("read schema version: %w", err)
	}

	return version, nil
}

// mostlyFree reports whether free pages make up at least one page in four of a database.
//
// Parameters:
//   - free: the free pages, from PRAGMA freelist_count.
//   - total: every page from PRAGMA page_count, free ones included.
//
// Returns:
//   - bool: true for a database with a quarter or more of its pages free.
func mostlyFree(free, total int64) bool {
	return total > 0 && free*compactShare >= total
}

// Rewrite rebuilds the database file with VACUUM. Then it checkpoints the write-ahead log and
// truncates it.
//
// That removes the bytes of rows that earlier writes deleted or overwrote from the free space of
// the file and from its log. Run after a write that removes something private, such as a
// credential, it leaves only the rows there are.
//
// It runs on the writer outside any transaction. A reader with an open snapshot stops the log from
// being truncated until the reader ends.
//
// The backups taken before migrations keep what they held.
//
// Parameters:
//   - ctx: bounds the rewrite and the checkpoint.
//
// Returns:
//   - error: [ErrReadOnly], or the rewrite or checkpoint failure.
func (s *Store) Rewrite(ctx context.Context) error {
	if s.writer == nil {
		return ErrReadOnly
	}

	_, err := s.writer.ExecContext(ctx, "VACUUM")
	if err != nil {
		return fmt.Errorf("rewrite database: %w", err)
	}

	_, err = s.writer.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)")
	if err != nil {
		return fmt.Errorf("rewrite database: %w", err)
	}

	return nil
}
