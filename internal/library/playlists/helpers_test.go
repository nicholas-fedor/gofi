// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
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

// everything answers that every item can play, for the tests of what the library stores.
type everything struct{}

// testNow is the time the test libraries tell.
var testNow = time.Date(2026, time.October, 13, 9, 30, 0, 0, time.UTC)

// Check reports every item available.
//
// Parameters:
//   - _: the context.
//   - items: the items.
//
// Returns:
//   - []Availability: [Available] for each.
//   - error: always nil.
func (everything) Check(_ context.Context, items []playback.Item) ([]Availability, error) {
	return make([]Availability, len(items)), nil
}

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

// testLibrary returns a library of a fresh database, which tells testNow and takes every entry
// for available.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Library: the library.
func testLibrary(t *testing.T) *Library {
	t.Helper()

	lib := NewLibrary(newStore(t))
	lib.UseChecker(everything{})
	lib.now = func() time.Time { return testNow }

	return lib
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
		Source: "navidrome:3", Ref: "tr-" + title, Title: title, Artist: "Massive Attack", Album: "Mezzanine",
		AlbumRef: "al-1", Format: media.Format{Codec: "FLAC", BitDepth: 24, SampleRate: 96000, Bitrate: 2300},
		Gain: media.NewGain(new(-6.5), new(0.98), new(-7.25), nil),
		Year: 1998, Disc: 2, Number: 3, TrackCount: 11, Duration: 5*time.Minute + 29*time.Second,
	}
}

// station returns a radio station's queue item, whose ref is its stream's address.
//
// Returns:
//   - playback.Item: the item.
func station() playback.Item {
	return playback.Item{
		Source: "radio", Ref: "https://ice.example/fip.mp3", Title: "FIP", Artist: "", Album: "", AlbumRef: "",
		Format: media.Format{Codec: "", BitDepth: 0, SampleRate: 0, Bitrate: 0}, Gain: media.Gain{}, Year: 0,
		Disc: 0, Number: 0, TrackCount: 0, Duration: 0,
	}
}

// titles returns the titles of a playlist's entries in position order, and checks that the
// positions are dense from 0.
//
// Parameters:
//   - t: the test.
//   - lib: the library.
//   - name: the playlist's name.
//
// Returns:
//   - []string: the titles.
func titles(t *testing.T, lib *Library, name string) []string {
	t.Helper()

	ctx := t.Context()

	playlist, err := lib.Find(ctx, name)
	require.NoError(t, err)

	rows, err := lib.db.Read().QueryContext(ctx,
		`SELECT position, title FROM playlist_entries WHERE playlist_id = ? ORDER BY position`, playlist.ID)
	require.NoError(t, err)

	defer rows.Close()

	found := []string{}

	for rows.Next() {
		var (
			pos   int
			title string
		)

		require.NoError(t, rows.Scan(&pos, &title))
		require.Equal(t, len(found), pos, "positions are dense from 0")

		found = append(found, title)
	}

	require.NoError(t, rows.Err())

	return found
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
