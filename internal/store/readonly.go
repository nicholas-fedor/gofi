// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

var (
	// ErrNoDatabase is returned by [OpenReadOnly] for a database that does not exist yet, or
	// holds no schema, as before gofi first opened it.
	ErrNoDatabase = errors.New("no database yet")
	// ErrReadOnly is returned by the writes of a store opened with [OpenReadOnly].
	ErrReadOnly = errors.New("database is open read-only")
	// ErrSchemaOutdated is returned by [OpenReadOnly] for a database an older gofi wrote, whose
	// schema needs the migrations only [Open] runs before this gofi can read it.
	ErrSchemaOutdated = errors.New("database needs migrating")
)

// OpenReadOnly opens the database at path for reading only, such as for a command that reads the
// settings while no gofi owns the data directory. It takes no lock and runs no migration. It
// creates nothing, so it never stands in the way of a gofi that starts meanwhile. Writes through
// the store fail with [ErrReadOnly].
//
// Parameters:
//   - ctx: bounds reading the schema version.
//   - path: the database file.
//
// Returns:
//   - *Store: the store, which the caller closes.
//   - error: [ErrNoDatabase] when there is no database yet, [ErrSchemaOutdated] when an older
//     gofi wrote it, [ErrNewerSchema] when a newer gofi wrote it, or the open failure.
func OpenReadOnly(ctx context.Context, path string) (*Store, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve path: %w", err)
	}

	_, err = os.Stat(abs)

	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, fmt.Errorf("%w: %s", ErrNoDatabase, abs)
	case err != nil:
		return nil, fmt.Errorf("open database: %w", err)
	default:
		// The database is there to read.
	}

	reader, err := sql.Open("sqlite", dsn(abs, readerParams))
	if err != nil {
		return nil, fmt.Errorf("open reader: %w", err)
	}

	reader.SetMaxOpenConns(readConns)

	err = checkReadable(ctx, reader, abs)
	if err != nil {
		return nil, errors.Join(err, reader.Close())
	}

	return &Store{writer: nil, reader: reader, tightened: nil, path: abs}, nil
}

// checkReadable checks that this gofi can read the schema of a database it does not migrate.
//
// Parameters:
//   - ctx: bounds the read.
//   - db: the database.
//   - path: the database file, for the errors.
//
// Returns:
//   - error: [ErrNoDatabase] for a database without a schema, [ErrSchemaOutdated] for one an
//     older gofi wrote, [ErrNewerSchema] for one a newer gofi wrote, or the read failure.
func checkReadable(ctx context.Context, db *sql.DB, path string) error {
	steps, err := embeddedMigrations()
	if err != nil {
		return err
	}

	current, err := schemaVersion(ctx, db)
	if err != nil {
		return err
	}

	switch {
	case current == 0:
		return fmt.Errorf("%w: %s", ErrNoDatabase, path)
	case current < len(steps):
		return fmt.Errorf("%w: schema %d, this gofi knows %d", ErrSchemaOutdated, current, len(steps))
	case current > len(steps):
		return fmt.Errorf("%w: schema %d, this gofi knows %d", ErrNewerSchema, current, len(steps))
	default:
		return nil
	}
}

// embeddedMigrations loads gofi's own schema migrations.
//
// Returns:
//   - []migration: the migrations, in version order.
//   - error: the load failure.
func embeddedMigrations() ([]migration, error) {
	migrations, err := fs.Sub(embedded, "migrations")
	if err != nil {
		return nil, fmt.Errorf("load migrations: %w", err)
	}

	return loadMigrations(migrations)
}
