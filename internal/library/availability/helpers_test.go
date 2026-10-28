// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package availability

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// testNow is the time the test libraries tell.
var testNow = time.Date(2026, time.October, 13, 9, 30, 0, 0, time.UTC)

// newStore opens a fresh database in a temporary directory, closed when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *store.Store: the database.
func newStore(t *testing.T) *store.Store {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	return db
}

// song returns a remote song's queue item with every metadata field set, so a round trip shows
// what the library loses.
//
// Parameters:
//   - title: the title, which the ref follows.
//
// Returns:
//   - playback.Item: the item.
func song(title string) playback.Item {
	return playback.Item{
		Source: "subsonic:3", Ref: "tr-" + title, Title: title, Artist: "Massive Attack", Album: "Mezzanine",
		AlbumRef: "al-1", Format: media.Format{Codec: "FLAC", BitDepth: 24, SampleRate: 96000, Bitrate: 2300},
		Gain: media.NewGain(new(-6.5), new(0.98), new(-7.25), nil),
		Year: 1998, Disc: 2, Number: 3, TrackCount: 11, Duration: 5*time.Minute + 29*time.Second,
	}
}

// exec runs statements on a database for a test's setup.
//
// Parameters:
//   - t: the test.
//   - db: the database.
//   - query: the statements.
func exec(t *testing.T, db *store.Store, query string) {
	t.Helper()

	require.NoError(t, db.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.ExecContext(t.Context(), query)

		return err
	}))
}

// writeFile creates a file with a little content in dir.
//
// Parameters:
//   - t: the test.
//   - dir: the directory.
//   - name: the file's name.
//
// Returns:
//   - string: the file's absolute path.
func writeFile(t *testing.T, dir, name string) string {
	t.Helper()

	path := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(path, []byte("fLaC"), 0o600))

	return path
}
