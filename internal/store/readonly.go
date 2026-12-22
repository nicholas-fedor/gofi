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

// emptyDSN names a private database in memory. Because every connection to it opens a database
// of its own, the store keeps exactly one connection open.
const emptyDSN = "file::memory:?_foreign_keys=1"

var (
	// ErrNoDatabase is returned by [OpenReadOnly] for a database that does not exist yet, or has no
	// schema, such as before gofi first opened it.
	ErrNoDatabase = errors.New("no database yet")
	// ErrReadOnly is returned by the writes of a store opened with [OpenReadOnly].
	ErrReadOnly = errors.New("database is open read-only")
	// ErrSchemaOutdated is returned by [OpenReadOnly] for a database an older gofi wrote, whose
	// schema needs the migrations only [Open] runs before this gofi can read it.
	ErrSchemaOutdated = errors.New("database needs migrating")
	// errNotFolder is returned for a database whose folder is a file.
	errNotFolder = errors.New("not a directory")
)

// OpenReadOnly opens the database at a path for reading only, such as for a command that reads the
// settings while no gofi runs on the data directory.
//
// It takes no lock, runs no migration, and creates nothing, so it never obstructs a gofi that
// starts meanwhile. Writes through the store fail with [ErrReadOnly].
//
// Parameters:
//   - ctx: bounds reading the schema version.
//   - path: the database file.
//
// Returns:
//   - *Store: the store. The caller closes it.
//   - error: [ErrNoDatabase] when there is no database yet, [ErrSchemaOutdated] when an older
//     gofi wrote it, [ErrNewerSchema] when a newer gofi wrote it, or the open failure.
func OpenReadOnly(ctx context.Context, path string) (*Store, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve path: %w", err)
	}

	_, err = os.Stat(abs)

	switch {
	case errors.Is(err, fs.ErrNotExist) && underFile(abs):
		return nil, fmt.Errorf("open database: %s: %w", filepath.Dir(abs), errNotFolder)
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

// underFile reports whether a path lies under a file. Windows reports such a path as missing, as it
// does a path whose file is not there.
//
// Parameters:
//   - path: the path.
//
// Returns:
//   - bool: whether the nearest parent that exists is a file.
func underFile(path string) bool {
	for dir := filepath.Dir(path); ; dir = filepath.Dir(dir) {
		info, err := os.Stat(dir)
		if err == nil {
			return !info.IsDir()
		}

		if dir == filepath.Dir(dir) {
			return false
		}
	}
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

// OpenEmpty opens an empty database in memory with gofi's schema and no rows, for reading only.
//
// It stands for a data directory gofi has not opened yet. A command that only reads then reports
// the directory as empty, with every setting at its default, and creates nothing on disk. Writes
// through the store fail with [ErrReadOnly], and its Path is empty.
//
// Parameters:
//   - ctx: bounds building the schema.
//
// Returns:
//   - *Store: the store. The caller closes it.
//   - error: the open or schema failure.
func OpenEmpty(ctx context.Context) (*Store, error) {
	migrations, err := fs.Sub(embedded, "migrations")
	if err != nil {
		return nil, fmt.Errorf("load migrations: %w", err)
	}

	db, err := sql.Open("sqlite", emptyDSN)
	if err != nil {
		return nil, fmt.Errorf("open empty database: %w", err)
	}

	// The database lasts as long as its one connection, which is kept open and idle between reads.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxIdleTime(0)
	db.SetConnMaxLifetime(0)

	building := &Store{writer: db, reader: nil, tightened: nil, path: ""}

	err = building.migrate(ctx, migrations)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("build empty database: %w", err), db.Close())
	}

	// query_only turns a write through the read pool into an error, as for every reader.
	_, err = db.ExecContext(ctx, "PRAGMA query_only = 1")
	if err != nil {
		return nil, errors.Join(fmt.Errorf("build empty database: %w", err), db.Close())
	}

	return &Store{writer: nil, reader: db, tightened: nil, path: ""}, nil
}
