// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scanner

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// testKey is the source key the tests give the catalog.
const testKey = "files"

// newLibrary copies the fixture tree to a temporary folder and opens an empty store.
//
// Parameters:
//   - t: the test. It removes the folder and closes the store when it ends.
//
// Returns:
//   - *store.Store: the empty store.
//   - string: the root of the copied fixture tree.
func newLibrary(t *testing.T) (*store.Store, string) {
	t.Helper()

	root := filepath.Join(t.TempDir(), "music")
	require.NoError(t, os.CopyFS(root, os.DirFS(filepath.Join("..", "testdata", "music"))))

	return newStore(t), root
}

// newStore opens an empty store in a temporary folder and closes it when the test ends.
//
// Parameters:
//   - tb: the test or benchmark, which removes the folder and closes the store when it ends.
//
// Returns:
//   - *store.Store: the empty store.
func newStore(tb testing.TB) *store.Store {
	tb.Helper()

	db, err := store.Open(tb.Context(), filepath.Join(tb.TempDir(), "gofi.db"), store.Options{})
	require.NoError(tb, err)
	tb.Cleanup(func() { assert.NoError(tb, db.Close()) })

	return db
}

// scan runs one full scan of roots against db and fails the test on a scan error.
//
// Parameters:
//   - t: the test, failed on a scan error.
//   - db: the store the scan writes to.
//   - roots: the folders to scan.
//
// Returns:
//   - source.ScanResult: what the scan found.
func scan(t *testing.T, db *store.Store, roots ...string) source.ScanResult {
	t.Helper()

	res, err := New(db).Scan(t.Context(), roots)
	require.NoError(t, err)

	return res
}

// indexedTracks returns every track in the index, by path.
//
// Parameters:
//   - t: the test, failed on a query error.
//   - db: the index.
//
// Returns:
//   - []local.Track: the tracks.
func indexedTracks(t *testing.T, db *store.Store) []local.Track {
	t.Helper()

	return tracksWhere(t, db, "1 = 1")
}

// tracksWhere returns the indexed tracks a SQL condition on the tracks table picks, by path, with
// every column the scanner writes.
//
// Parameters:
//   - t: the test, failed on a query error.
//   - db: the index.
//   - where: the condition.
//   - args: its arguments.
//
// Returns:
//   - []local.Track: the tracks.
func tracksWhere(t *testing.T, db *store.Store, where string, args ...any) []local.Track {
	t.Helper()

	rows, err := db.Read().QueryContext(t.Context(), `
		SELECT id, root, path, size, mtime, codec, title, artist, album, album_artist, filed_artist, genre, track_no,
			disc_no, year, duration_ms, COALESCE(stream_codec, ''), COALESCE(bit_depth, 0),
			COALESCE(sample_rate, 0), track_gain, track_peak, album_gain, album_peak
		FROM tracks WHERE `+where+` ORDER BY path`, args...)
	require.NoError(t, err)

	defer func() { _ = rows.Close() }()

	var tracks []local.Track

	for rows.Next() {
		var (
			track    local.Track
			path     []byte
			mtime    int64
			duration int64
			gain     [4]sql.NullFloat64
		)

		require.NoError(t, rows.Scan(
			&track.ID, &track.Root, &path, &track.Size, &mtime, &track.Codec, &track.Title, &track.Artist,
			&track.Album, &track.AlbumArtist, &track.FiledArtist, &track.Genre, &track.TrackNo, &track.DiscNo, &track.Year,
			&duration,
			&track.StreamCodec, &track.BitDepth, &track.SampleRate, &gain[0], &gain[1], &gain[2], &gain[3],
		))

		track.Path, track.ModTime = string(path), time.Unix(0, mtime)
		track.Duration, track.Gain = time.Duration(duration)*time.Millisecond, store.GainOf(gain)

		tracks = append(tracks, track)
	}

	require.NoError(t, rows.Err())

	return tracks
}
