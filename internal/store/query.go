// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"database/sql"
)

// Querier runs queries, as the read pool and a write transaction do.
type Querier interface {
	// QueryContext runs a query, as [sql.DB.QueryContext] does.
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// Execer runs statements, as a write transaction does.
type Execer interface {
	// ExecContext runs a statement, as [sql.Tx.ExecContext] does.
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// Rows runs a query and reads each of its rows with scan, in order. It closes the rows and
// reports a failure of the iteration as well as of the query. The caller says what it queried
// in its own wrap.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the read pool, or the transaction of a change.
//   - scan: reads one row, wrapping its own failure.
//   - query: the query.
//   - args: the query's arguments.
//
// Returns:
//   - []T: the rows read, or nil when there are none.
//   - error: the query, scan or iteration failure.
func Rows[T any](
	ctx context.Context, db Querier, scan func(rows *sql.Rows) (T, error), query string, args ...any,
) ([]T, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err //nolint:wrapcheck // The caller says what it queried.
	}

	defer func() { _ = rows.Close() }()

	var found []T

	for rows.Next() {
		item, scanErr := scan(rows)
		if scanErr != nil {
			return nil, scanErr
		}

		found = append(found, item)
	}

	err = rows.Err()
	if err != nil {
		return nil, err //nolint:wrapcheck // The caller says what it queried.
	}

	return found, nil
}

// Affected runs a statement and returns how many rows it changed.
//
// Parameters:
//   - ctx: bounds the statement.
//   - db: the transaction of a change.
//   - stmt: the statement.
//   - args: the statement's arguments.
//
// Returns:
//   - int64: how many rows the statement changed.
//   - error: the statement's failure. The caller says what it changed in its own wrap.
func Affected(ctx context.Context, db Execer, stmt string, args ...any) (int64, error) {
	result, err := db.ExecContext(ctx, stmt, args...)
	if err != nil {
		return 0, err //nolint:wrapcheck // The caller says what it changed.
	}

	changed, err := result.RowsAffected()
	if err != nil {
		return 0, err //nolint:wrapcheck // The caller says what it changed.
	}

	return changed, nil
}
