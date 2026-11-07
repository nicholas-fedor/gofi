// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scan

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// TestMain runs the tests with the home and XDG directories in a temporary directory, so the
// music folders the indexer reads from ~ and the OS music folder never touch the user's own.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// formatRow is the format columns of one indexed track, with NULL read as "" or 0.
type formatRow struct {
	// codec is the stream codec.
	codec string
	// bitDepth and sampleRate are the bit depth and sample rate.
	bitDepth, sampleRate int
	// probed is whether the track's header was read.
	probed bool
}

// fixtureDuration is the length of every fixture track.
const fixtureDuration = 250 * time.Millisecond

// formatRows returns the format columns of every indexed track, by title.
//
// Parameters:
//   - t: the test, failed on a query error.
//   - db: the index.
//
// Returns:
//   - map[string]formatRow: the columns by title.
func formatRows(t *testing.T, db *store.Store) map[string]formatRow {
	t.Helper()

	rows, err := db.Read().QueryContext(t.Context(), `
		SELECT title, COALESCE(stream_codec, ''), COALESCE(bit_depth, 0), COALESCE(sample_rate, 0), probed
		FROM tracks`)
	require.NoError(t, err)

	defer rows.Close()

	formats := map[string]formatRow{}

	for rows.Next() {
		var (
			title string
			row   formatRow
		)

		require.NoError(t, rows.Scan(&title, &row.codec, &row.bitDepth, &row.sampleRate, &row.probed))

		formats[title] = row
	}

	require.NoError(t, rows.Err())

	return formats
}

// forget makes the index hold tracks the way a database indexed before formats were recorded
// does: with no format and not probed.
//
// Parameters:
//   - tb: the test or benchmark, failed on a write error.
//   - db: the index.
//   - titles: the titles of the tracks to forget the formats of, or none for every track.
func forget(tb testing.TB, db *store.Store, titles ...string) {
	tb.Helper()

	query := "UPDATE tracks SET stream_codec = NULL, bit_depth = NULL, sample_rate = NULL, probed = 0"
	if len(titles) > 0 {
		query += " WHERE title IN (SELECT value FROM json_each(?))"
	}

	// A string slice always encodes, so Marshal cannot fail.
	list, _ := json.Marshal(titles)

	require.NoError(tb, db.Write(tb.Context(), func(tx *sql.Tx) error {
		if len(titles) == 0 {
			_, execErr := tx.ExecContext(tb.Context(), query)

			return execErr
		}

		_, execErr := tx.ExecContext(tb.Context(), query, string(list))

		return execErr
	}))
}

// trackCount returns the number of rows in the tracks table.
func trackCount(t *testing.T, db *store.Store) int {
	t.Helper()

	var n int
	require.NoError(t, db.Read().QueryRowContext(t.Context(),
		"SELECT count(*) FROM tracks").Scan(&n))

	return n
}

// byTitle returns the one indexed track with the given title and fails the test
// unless exactly one matches.
func byTitle(t *testing.T, db *store.Store, title string) local.Track {
	t.Helper()

	tracks := tracksWhere(t, db, "title = ?", title)
	require.Len(t, tracks, 1, title)

	return tracks[0]
}

// TestScanReadsTags covers a first scan of the fixture tree:
//   - the added and failed counts.
//   - the error for the broken file.
//   - the tags, durations and formats read from flac, mp3, ogg and untagged wav files, each
//     recorded as probed.
func TestScanReadsTags(t *testing.T) {
	t.Parallel()

	db, root := newLibrary(t)

	res := scan(t, db, root)
	assert.Equal(t, 4, res.Added, "flac, mp3, ogg and wav")
	assert.Equal(t, 1, res.Failed, "the broken flac")
	require.Len(t, res.Errors, 1)
	assert.Contains(t, res.Errors[0].Error(), "broken.flac")
	assert.Empty(t, res.Missing)

	angel := byTitle(t, db, "Angel")
	assert.Equal(t, filepath.Join(root, "Massive Attack", "Mezzanine", "01 Angel.flac"), angel.Path)
	assert.Equal(t, root, angel.Root)
	assert.Equal(t, "Massive Attack", angel.Artist)
	assert.Equal(t, "Massive Attack", angel.AlbumArtist)
	assert.Equal(t, "Mezzanine", angel.Album)
	assert.Equal(t, "Trip Hop", angel.Genre)
	assert.Equal(t, 1, angel.TrackNo)
	assert.Equal(t, 1, angel.DiscNo)
	assert.Equal(t, 1998, angel.Year)
	assert.Equal(t, "flac", angel.Codec)
	assert.Equal(t, fixtureDuration, angel.Duration)
	assert.Equal(t, audio.Format{Codec: "FLAC", BitDepth: 16, SampleRate: 44_100}, angel.Format())

	teardrop := byTitle(t, db, "Teardrop")
	assert.Equal(t, 3, teardrop.TrackNo)
	assert.InDelta(t, fixtureDuration, teardrop.Duration, float64(100*time.Millisecond),
		"mp3 keeps encoder padding")
	assert.Equal(t, audio.Format{Codec: "MP3", BitDepth: 0, SampleRate: 44_100}, teardrop.Format())

	joga := byTitle(t, db, "Jóga")
	assert.Equal(t, "Björk", joga.Artist)
	assert.Equal(t, 2, joga.TrackNo)
	assert.Equal(t, audio.Format{Codec: "VORBIS", BitDepth: 0, SampleRate: 44_100}, joga.Format())

	wav := byTitle(t, db, "untagged demo")
	assert.Empty(t, wav.Artist, "a wav without tags is titled by its file name")
	assert.Equal(t, fixtureDuration, wav.Duration)
	assert.Equal(t, audio.Format{Codec: "WAV", BitDepth: 16, SampleRate: 44_100}, wav.Format())

	assert.Equal(t, map[string]formatRow{
		"Angel":         {codec: "FLAC", bitDepth: 16, sampleRate: 44_100, probed: true},
		"Teardrop":      {codec: "MP3", bitDepth: 0, sampleRate: 44_100, probed: true},
		"Jóga":          {codec: "VORBIS", bitDepth: 0, sampleRate: 44_100, probed: true},
		"untagged demo": {codec: "WAV", bitDepth: 16, sampleRate: 44_100, probed: true},
	}, formatRows(t, db))

	var zeros int
	require.NoError(t, db.Read().QueryRowContext(t.Context(), `
		SELECT count(*) FROM tracks WHERE stream_codec = '' OR bit_depth = 0 OR sample_rate = 0`).Scan(&zeros))
	assert.Zero(t, zeros, "a format the header does not give is NULL, such as the bit depth of an MP3")
}

// TestRescanBackfillsFormats covers the first scan of tracks indexed before formats were
// recorded. Each unchanged file has only its header read, so it counts as unchanged. It keeps
// the tags the index holds, even one edited since, and gains the format a full read records.
func TestRescanBackfillsFormats(t *testing.T) {
	t.Parallel()

	db, root := newLibrary(t)
	scan(t, db, root)

	want := formatRows(t, db)
	want["Angel (edited)"] = want["Angel"]
	delete(want, "Angel")

	forget(t, db)
	require.NoError(t, db.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.ExecContext(t.Context(), "UPDATE tracks SET title = 'Angel (edited)' WHERE title = 'Angel'")

		return err
	}))

	res := scan(t, db, root)
	assert.Equal(t, source.ScanResult{Unchanged: 4, Failed: 1, Errors: res.Errors}, res, "only the broken file fails")
	assert.Equal(t, want, formatRows(t, db), "the tags are not read again")
}

// TestFailedProbeIsRecorded covers backfilling a file whose header the probe does not
// recognize. The scan reports no error, and the file is recorded as probed with no format. A
// later scan does not read it again, even once its header would read.
func TestFailedProbeIsRecorded(t *testing.T) {
	t.Parallel()

	db, root := newLibrary(t)
	scan(t, db, root)

	wav := filepath.Join(root, "Loose", "untagged demo.wav")

	original, err := os.ReadFile(wav)
	require.NoError(t, err)

	info, err := os.Stat(wav)
	require.NoError(t, err)

	// rewrite replaces the file's bytes and keeps its size and change time, so the scan sees
	// it as unchanged.
	rewrite := func(data []byte) {
		require.NoError(t, os.WriteFile(wav, data, 0o600))
		require.NoError(t, os.Chtimes(wav, info.ModTime(), info.ModTime()))
	}

	forget(t, db, "untagged demo")
	rewrite(make([]byte, len(original)))

	res := scan(t, db, root)
	assert.Equal(t, source.ScanResult{Unchanged: 4, Failed: 1, Errors: res.Errors}, res, "an unknown header is no error")
	assert.Equal(t, formatRow{codec: "", bitDepth: 0, sampleRate: 0, probed: true}, formatRows(t, db)["untagged demo"])

	rewrite(original)

	res = scan(t, db, root)
	assert.Equal(t, source.ScanResult{Unchanged: 4, Failed: 1, Errors: res.Errors}, res)
	assert.Equal(t, formatRow{codec: "", bitDepth: 0, sampleRate: 0, probed: true}, formatRows(t, db)["untagged demo"],
		"a file is probed once")
}

// TestBackfillUnreadable covers backfilling a file the scan cannot open. The failure is
// reported, and the file stays unprobed. The next scan that can open it records its format.
func TestBackfillUnreadable(t *testing.T) {
	t.Parallel()

	if os.Geteuid() == 0 {
		t.Skip("root ignores file permissions")
	}

	db, root := newLibrary(t)
	scan(t, db, root)

	mp3 := filepath.Join(root, "Massive Attack", "Mezzanine", "03 Teardrop.mp3")

	forget(t, db, "Teardrop")
	require.NoError(t, os.Chmod(mp3, 0o000))
	t.Cleanup(func() { _ = os.Chmod(mp3, 0o600) })

	res := scan(t, db, root)
	assert.Equal(t, 3, res.Unchanged)
	assert.Equal(t, 2, res.Failed, "the broken file and the locked one")
	require.Len(t, res.Errors, 2)
	assert.Contains(t, res.Errors[0].Error()+res.Errors[1].Error(), "03 Teardrop.mp3")
	assert.Equal(t, formatRow{codec: "", bitDepth: 0, sampleRate: 0, probed: false}, formatRows(t, db)["Teardrop"])

	require.NoError(t, os.Chmod(mp3, 0o600))

	res = scan(t, db, root)
	assert.Equal(t, source.ScanResult{Unchanged: 4, Failed: 1, Errors: res.Errors}, res)
	assert.Equal(t, formatRow{codec: "MP3", bitDepth: 0, sampleRate: 44_100, probed: true}, formatRows(t, db)["Teardrop"])
}

// TestRescanIsIncremental covers a rescan. It skips unchanged files and re-reads a file whose
// modification time moved. It removes a deleted file.
func TestRescanIsIncremental(t *testing.T) {
	t.Parallel()

	db, root := newLibrary(t)
	scan(t, db, root)

	res := scan(t, db, root)
	assert.Equal(t, source.ScanResult{Unchanged: 4, Failed: 1, Errors: res.Errors}, res)

	angel := filepath.Join(root, "Massive Attack", "Mezzanine", "01 Angel.flac")
	later := time.Now().Add(time.Hour)
	require.NoError(t, os.Chtimes(angel, later, later))
	require.NoError(t, os.Remove(filepath.Join(root, "Massive Attack", "Mezzanine",
		"03 Teardrop.mp3")))

	res = scan(t, db, root)
	assert.Equal(t, 1, res.Updated)
	assert.Equal(t, 1, res.Removed)
	assert.Equal(t, 2, res.Unchanged)
	assert.Equal(t, 3, trackCount(t, db))
}

// TestMissingRootKeepsTracks covers a root that disappears, as when a drive is
// unmounted: it is reported missing and its tracks stay in the library.
func TestMissingRootKeepsTracks(t *testing.T) {
	t.Parallel()

	db, root := newLibrary(t)
	scan(t, db, root)

	unmounted := root + "-unmounted"
	require.NoError(t, os.Rename(root, unmounted))

	res := scan(t, db, root)
	assert.Equal(t, []string{root}, res.Missing)
	assert.Zero(t, res.Removed)
	assert.Equal(t, 4, trackCount(t, db), "an unmounted drive does not empty the library")
}

// TestUnreadableSubfolderBlocksPruning covers a subfolder the scanner cannot read:
// the failure is counted and the tracks it hides are not pruned.
func TestUnreadableSubfolderBlocksPruning(t *testing.T) {
	t.Parallel()

	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}

	db, root := newLibrary(t)
	scan(t, db, root)

	locked := filepath.Join(root, "Massive Attack")
	require.NoError(t, os.Chmod(locked, 0o000))
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })

	res := scan(t, db, root)
	assert.Positive(t, res.Failed)
	assert.Zero(t, res.Removed, "files hidden by an error are not removed")
	assert.Equal(t, 4, trackCount(t, db))
}

// TestRemovedRootIsDropped covers scanning a different set of roots, which drops the tracks of
// roots that are not configured, including scanning with no roots.
func TestRemovedRootIsDropped(t *testing.T) {
	t.Parallel()

	db, root := newLibrary(t)
	scan(t, db, root)

	other := t.TempDir()

	res := scan(t, db, other)
	assert.Equal(t, 4, res.Removed)
	assert.Zero(t, trackCount(t, db))

	scan(t, db, root)

	res = scan(t, db)
	assert.Equal(t, 4, res.Removed, "no folders means no tracks")
}

// TestScanCanceled covers a scan whose context is already canceled, which returns
// [context.Canceled].
func TestScanCanceled(t *testing.T) {
	t.Parallel()

	db, root := newLibrary(t)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := NewScanner(db).Scan(ctx, []string{root})
	require.ErrorIs(t, err, context.Canceled)
}

// TestAppendCapped covers keeping only the first errors of a scan.
func TestAppendCapped(t *testing.T) {
	t.Parallel()

	errs := make([]error, 0, maxErrors+5)
	for range maxErrors + 5 {
		errs = append(errs, context.Canceled)
	}

	assert.Len(t, appendCapped(nil, errs...), maxErrors)
	assert.Len(t, appendCapped(errs[:maxErrors], context.Canceled), maxErrors)
}

// TestScannerReadPanic covers a read that panics, which fails that file alone.
func TestScannerReadPanic(t *testing.T) {
	t.Parallel()

	// A nil folder makes the open panic, as a parser tripped by a malformed file would.
	track, err := (&Scanner{}).read(t.Context(), nil, job{rel: "a.flac", path: "/music/a.flac"})

	require.ErrorIs(t, err, errPanic)
	require.ErrorContains(t, err, "/music/a.flac")
	assert.Equal(t, local.Track{}, track)
}
