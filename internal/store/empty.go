// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
)

// emptyDSN names a private database in memory. Every connection to it opens a database of its
// own, so the store keeps exactly one connection open.
const emptyDSN = "file::memory:?_foreign_keys=1"

// OpenEmpty opens an empty database in memory with gofi's schema and no rows, for reading only. It
// stands for a data directory gofi has not opened yet. A command that only reads then reports the
// directory as empty, with every setting at its default. It creates nothing on disk. Writes through
// the store fail with [ErrReadOnly]. Its Path is empty, as it has no file.
//
// Parameters:
//   - ctx: bounds building the schema.
//
// Returns:
//   - *Store: the store, which the caller closes.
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

	// The database lives as long as its one connection, which stays open and idle between reads.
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
