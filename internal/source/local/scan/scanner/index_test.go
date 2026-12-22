// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scanner

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source/local"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// breakIndex runs statements that make the index refuse what a test needs it to refuse.
//
// Parameters:
//   - t: the test, failed on a write error.
//   - db: the index.
//   - statements: the SQL.
func breakIndex(t *testing.T, db *store.Store, statements string) {
	t.Helper()

	require.NoError(t, db.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.ExecContext(t.Context(), statements)

		return err
	}))
}

// TestIndexFailures covers each index read and write reporting its failure. The failures are
// statements that cannot be prepared because the table is gone, and rows the database refuses one
// at a time.
func TestIndexFailures(t *testing.T) {
	t.Parallel()

	track := local.Track{
		Path: "/music/a.flac", Root: "/music", Title: "a", Codec: "flac", StreamCodec: "FLAC",
		ModTime: time.Unix(0, 1), BitDepth: 16, SampleRate: 44_100,
	}

	// header and tagged are an unchanged file whose header, or whose loudness and sort tags, were
	// read.
	header := outcome{track: track, refresh: refresh{header: true}}
	tagged := outcome{track: track, refresh: refresh{tags: true}}

	// tests lists each index call and how the index is broken before it.
	tests := []struct {
		// name names the case.
		name string
		// broken holds the statements that break the index.
		broken string
		// call makes the call and returns its error.
		call func(ctx context.Context, s *Scanner) error
	}{
		{
			name: "upsert prepare", broken: "DROP TABLE tracks",
			call: func(ctx context.Context, s *Scanner) error { return s.upsert(ctx, []local.Track{track}) },
		},
		{
			name:   "upsert row",
			broken: "CREATE TRIGGER refuse BEFORE INSERT ON tracks BEGIN SELECT RAISE(ABORT, 'refused'); END",
			call:   func(ctx context.Context, s *Scanner) error { return s.upsert(ctx, []local.Track{track}) },
		},
		{
			name: "refreshed prepare", broken: "DROP TABLE tracks",
			call: func(ctx context.Context, s *Scanner) error { return s.saveRefreshed(ctx, []outcome{header}) },
		},
		{
			name: "refreshed tags prepare", broken: "ALTER TABLE tracks DROP COLUMN tags_read",
			call: func(ctx context.Context, s *Scanner) error { return s.saveRefreshed(ctx, []outcome{header}) },
		},
		{
			name: "formats row",
			broken: `INSERT INTO tracks (root, path, size, mtime, codec, title)
					VALUES ('/music', CAST('/music/a.flac' AS BLOB), 1, 1, 'flac', 'a');
				CREATE TRIGGER refuse BEFORE UPDATE ON tracks BEGIN SELECT RAISE(ABORT, 'refused'); END`,
			call: func(ctx context.Context, s *Scanner) error { return s.saveRefreshed(ctx, []outcome{header}) },
		},
		{
			name: "tags row",
			broken: `INSERT INTO tracks (root, path, size, mtime, codec, title)
					VALUES ('/music', CAST('/music/a.flac' AS BLOB), 1, 1, 'flac', 'a');
				CREATE TRIGGER refuse BEFORE UPDATE ON tracks BEGIN SELECT RAISE(ABORT, 'refused'); END`,
			call: func(ctx context.Context, s *Scanner) error { return s.saveRefreshed(ctx, []outcome{tagged}) },
		},
		{
			name: "keys row",
			broken: `INSERT INTO tracks (root, path, size, mtime, codec, title)
					VALUES ('/music', CAST('/music/a.flac' AS BLOB), 1, 1, 'flac', 'a');
				CREATE TRIGGER refuse BEFORE UPDATE OF title_key ON tracks BEGIN SELECT RAISE(ABORT, 'refused'); END`,
			call: func(ctx context.Context, s *Scanner) error { return s.saveRefreshed(ctx, []outcome{tagged}) },
		},
		{
			name: "regroup read", broken: "DROP TABLE tracks",
			call: func(ctx context.Context, s *Scanner) error { return s.regroup(ctx, filepath.FromSlash("/music")) },
		},
		{
			name: "regroup row",
			broken: filepath.FromSlash(`INSERT INTO tracks (root, path, size, mtime, codec, title, artist, album)
					VALUES ('/music', CAST('/music/a.flac' AS BLOB), 1, 1, 'flac', 'a', 'Air', 'Hits'),
						('/music', CAST('/music/b.flac' AS BLOB), 1, 1, 'flac', 'b', 'Blur', 'Hits');
				CREATE TRIGGER refuse BEFORE UPDATE ON tracks BEGIN SELECT RAISE(ABORT, 'refused'); END`),
			call: func(ctx context.Context, s *Scanner) error { return s.regroup(ctx, filepath.FromSlash("/music")) },
		},
		{
			name: "entries", broken: "DROP TABLE tracks",
			call: func(ctx context.Context, s *Scanner) error {
				_, err := s.entriesUnder("/music", ".").peek(ctx)

				return err
			},
		},
		{
			name: "prune", broken: "DROP TABLE tracks",
			call: func(ctx context.Context, s *Scanner) error {
				_, err := s.prune(ctx, []string{"/music/a.flac"})

				return err
			},
		},
		{
			name: "drop other roots", broken: "DROP TABLE tracks",
			call: func(ctx context.Context, s *Scanner) error {
				_, err := s.dropOtherRoots(ctx, []string{"/music"})

				return err
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			db := newStore(t)
			breakIndex(t, db, tt.broken)

			require.Error(t, tt.call(t.Context(), New(db)))
		})
	}
}

// TestScanWriteFailure covers a scan whose writes the index refuses, which fails the scan rather
// than reporting the files as read.
func TestScanWriteFailure(t *testing.T) {
	t.Parallel()

	db, root := newLibrary(t)
	breakIndex(t, db, "CREATE TRIGGER refuse BEFORE INSERT ON tracks BEGIN SELECT RAISE(ABORT, 'refused'); END")

	_, err := New(db).Scan(t.Context(), []string{root})
	require.ErrorContains(t, err, "refused")
	assert.Zero(t, trackCount(t, db))
}

// TestNullColumns covers writing a format column. A known value is stored, and an unknown one,
// empty or 0, is NULL.
func TestNullColumns(t *testing.T) {
	t.Parallel()

	assert.Equal(t, sql.NullString{String: "FLAC", Valid: true}, nullText("FLAC"))
	assert.Equal(t, sql.NullString{String: "", Valid: false}, nullText(""))
	assert.Equal(t, sql.NullInt64{Int64: 44_100, Valid: true}, nullCount(44_100))
	assert.Equal(t, sql.NullInt64{Int64: 0, Valid: false}, nullCount(0))
}
