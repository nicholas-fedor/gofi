// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"path/filepath"
	"strings"

	// Registers the pure-Go "sqlite" driver.
	_ "modernc.org/sqlite"
)

// Store is an open gofi database.
type Store struct {
	writer *sql.DB
	reader *sql.DB
	path   string
	// tightened lists the files Open made readable by the owner only.
	tightened []string
}

// Options configures [Open].
type Options struct {
	// Migrations holds the numbered *.sql schema migrations. Nil means gofi's own.
	Migrations fs.FS
}

const (
	// dirMode keeps the data directory private to the user.
	dirMode = 0o700
	// readConns bounds the read pool. Reads are short, so a few connections are enough.
	readConns = 4
	// hardenParams are on every connection. Defensive mode refuses the statements that can corrupt a
	// database, such as writes to its schema. trusted_schema(0) keeps a schema changed outside gofi
	// from running functions with side effects in its views and triggers.
	hardenParams = "&_defensive=1&_pragma=trusted_schema(0)"
	// writerParams configures the writer connection. _txlock=immediate makes every transaction take
	// the write lock up front, so concurrent writers wait instead of failing to upgrade.
	writerParams = "_busy_timeout=5000&_journal_mode=WAL&_synchronous=NORMAL&_foreign_keys=1" +
		"&_txlock=immediate" + hardenParams
	// readerParams configures the read pool, where query_only turns accidental writes into errors.
	readerParams = "_busy_timeout=5000&_foreign_keys=1&_query_only=1" + hardenParams
)

// embedded holds gofi's own schema migrations.
//
//go:embed migrations/*.sql
var embedded embed.FS

// Open opens or creates the database at path and migrates it to the latest schema.
//
// The database, the WAL and shared-memory files SQLite keeps beside it, and the backups of earlier
// schemas are readable by the owner only. Open creates the database that way, and takes the group's
// and everyone else's permissions off any of them that have some, which [Store.Tightened] lists.
//
// Parameters:
//   - ctx: bounds opening and migrating.
//   - path: the database file, whose directory is created with owner-only permissions.
//   - opts: optional settings.
//
// Returns:
//   - *Store: the open store.
//   - error: [ErrNewerSchema] when a newer gofi wrote the database, or the failure to open or migrate
//     it.
func Open(ctx context.Context, path string, opts Options) (*Store, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve path: %w", err)
	}

	tightened, err := prepare(abs)
	if err != nil {
		return nil, err
	}

	migrations := opts.Migrations
	if migrations == nil {
		migrations, err = fs.Sub(embedded, "migrations")
		if err != nil {
			return nil, fmt.Errorf("load migrations: %w", err)
		}
	}

	writer, err := sql.Open("sqlite", dsn(abs, writerParams))
	if err != nil {
		return nil, fmt.Errorf("open writer: %w", err)
	}

	// SQLite allows one writer. Limiting the writer to one connection serializes writes in Go
	// instead of returning busy errors.
	writer.SetMaxOpenConns(1)

	opened := &Store{writer: writer, reader: nil, tightened: tightened, path: abs}

	err = opened.migrate(ctx, migrations)
	if err != nil {
		_ = writer.Close()

		return nil, err
	}

	err = opened.compact(ctx)
	if err != nil {
		_ = writer.Close()

		return nil, err
	}

	// The read pool opens after migration and compaction. It then reads only the migrated schema,
	// and has no read open that would stall the rewrite.
	reader, err := sql.Open("sqlite", dsn(abs, readerParams))
	if err != nil {
		_ = writer.Close()

		return nil, fmt.Errorf("open reader: %w", err)
	}

	reader.SetMaxOpenConns(readConns)

	opened.reader = reader

	return opened, nil
}

// Backup writes a consistent copy of the database to a file that must not exist yet, readable by
// the owner only. A store opened with [OpenReadOnly] refuses with [ErrReadOnly].
//
// Parameters:
//   - ctx: bounds the backup.
//   - dest: the file to create.
//
// Returns:
//   - error: [ErrReadOnly], or the failure to create or write the file.
func (s *Store) Backup(ctx context.Context, dest string) error {
	if s.writer == nil {
		return ErrReadOnly
	}

	err := createBackup(dest)
	if err != nil {
		return err
	}

	_, err = s.writer.ExecContext(ctx, "VACUUM INTO ?", dest)
	if err != nil {
		return errors.Join(fmt.Errorf("back up database: %w", err), removeFailed(dest))
	}

	return nil
}

// Close closes the connection pools.
//
// Returns:
//   - error: the close failure.
func (s *Store) Close() error {
	err := s.reader.Close()
	if s.writer != nil {
		err = errors.Join(err, s.writer.Close())
	}

	if err != nil {
		return fmt.Errorf("close database: %w", err)
	}

	return nil
}

// Read returns the read-only connection pool, through which writes fail.
//
// Returns:
//   - *[sql.DB]: the pool, which the store closes.
func (s *Store) Read() *sql.DB {
	return s.reader
}

// View runs read in one read transaction, so every query in it sees the same snapshot of the
// database, whatever is written meanwhile.
//
// Parameters:
//   - ctx: bounds the transaction.
//   - read: runs the queries.
//
// Returns:
//   - error: read's failure, or the failure to begin the transaction.
func (s *Store) View(ctx context.Context, read func(tx *sql.Tx) error) error {
	tx, err := s.reader.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin read: %w", err)
	}

	// A read changes nothing. Its transaction ends without a commit whether the read failed or not.
	return errors.Join(read(tx), rollback(tx))
}

// Write runs apply in a write transaction, committing when apply returns nil and rolling back
// otherwise, one at a time. A store opened with [OpenReadOnly] refuses with [ErrReadOnly].
//
// Parameters:
//   - ctx: bounds the wait for the writes before it, and the transaction.
//   - apply: makes the changes.
//
// Returns:
//   - error: [ErrReadOnly], the failure of apply, or the failure to begin or commit.
func (s *Store) Write(ctx context.Context, apply func(tx *sql.Tx) error) error {
	if s.writer == nil {
		return ErrReadOnly
	}

	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin write: %w", err)
	}

	err = apply(tx)
	if err != nil {
		return errors.Join(err, rollback(tx))
	}

	err = tx.Commit()
	if err != nil {
		return fmt.Errorf("commit write: %w", err)
	}

	return nil
}

// dsn builds a driver connection string for path. The path is URI-encoded, so spaces and other
// special characters survive.
//
// A Windows path gets a slash before its drive, as in file:///C:/gofi.db. SQLite takes what follows
// two slashes as a host otherwise. See https://www.sqlite.org/uri.html.
//
// Parameters:
//   - path: the absolute path of the database file.
//   - params: the connection's query parameters, already encoded.
//
// Returns:
//   - string: the connection string.
func dsn(path, params string) string {
	path = filepath.ToSlash(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}

	uri := url.URL{
		Scheme:      "file",
		Opaque:      "",
		User:        nil,
		Host:        "",
		Path:        path,
		RawPath:     "",
		OmitHost:    false,
		ForceQuery:  false,
		RawQuery:    params,
		Fragment:    "",
		RawFragment: "",
	}

	return uri.String()
}

// rollback rolls a transaction back, ignoring one that already ended.
//
// Parameters:
//   - tx: the transaction.
//
// Returns:
//   - error: the rollback failure.
func rollback(tx *sql.Tx) error {
	err := tx.Rollback()
	if err != nil && !errors.Is(err, sql.ErrTxDone) {
		return fmt.Errorf("rollback write: %w", err)
	}

	return nil
}
