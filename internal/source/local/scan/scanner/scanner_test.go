// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scanner

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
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

// TestMain runs the tests with the home and XDG directories in a temporary directory. A scan
// then never reads the user's own.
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

// forget puts the tracks of the index back to how a database indexed before formats were recorded
// has them, with no format and not probed.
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
//
// Parameters:
//   - t: the test.
//   - db: the database.
//
// Returns:
//   - int: the count.
func trackCount(t *testing.T, db *store.Store) int {
	t.Helper()

	var n int
	require.NoError(t, db.Read().QueryRowContext(t.Context(),
		"SELECT count(*) FROM tracks").Scan(&n))

	return n
}

// byTitle returns the indexed track that has a title, and fails the test unless exactly one track
// has it.
//
// Parameters:
//   - t: the test.
//   - db: the database.
//   - title: the title.
//
// Returns:
//   - local.Track: the track.
func byTitle(t *testing.T, db *store.Store, title string) local.Track {
	t.Helper()

	tracks := tracksWhere(t, db, "title = ?", title)
	require.Len(t, tracks, 1, title)

	return tracks[0]
}

// TestScanReadsTags covers a first scan of the fixture tree:
//   - the added and failed counts.
//   - the error for the broken file.
//   - the tags, durations, and formats read from FLAC, MP3, Ogg, and untagged WAV files, each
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
	assert.Equal(t, fixtureDuration, teardrop.Duration, "the LAME tag's delay and padding are left out")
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

// TestRescanBackfillsFormats covers the first scan of tracks indexed before formats were recorded.
//
// Each unchanged file has only its header read, so it counts as unchanged. Its tags in the index
// are untouched, even one edited there since, and it gains the format a full read records.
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

// TestFailedProbeIsRecorded covers backfilling a file whose header the probe does not recognize.
// The scan reports no error, and the file is recorded as probed with no format. A later scan does
// not read it again, even once its header would read.
func TestFailedProbeIsRecorded(t *testing.T) {
	t.Parallel()

	db, root := newLibrary(t)
	scan(t, db, root)

	wav := filepath.Join(root, "Loose", "untagged demo.wav")

	original, err := os.ReadFile(wav)
	require.NoError(t, err)

	info, err := os.Stat(wav)
	require.NoError(t, err)

	// rewrite replaces the file's bytes and keeps its size and change time. The scan then treats
	// the file as unchanged.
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
// reported, and the file is still recorded as not probed. The next scan that can open it records
// its format.
func TestBackfillUnreadable(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("this user reads every file")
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

// TestRescanIsIncremental covers a rescan. It skips unchanged files, re-reads a file whose
// modification time moved, and removes a deleted file.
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

// TestRescanReadsTagsAgain covers a scan of unchanged files whose tags the index marks as not read. Each file
// gets its current tags back and counts as updated. Its length stays as it is, since the file is not read whole.
func TestRescanReadsTagsAgain(t *testing.T) {
	t.Parallel()

	db, root := newLibrary(t)
	scan(t, db, root)

	want := indexedTracks(t, db)
	for i := range want {
		want[i].Duration = time.Millisecond
	}

	require.NoError(t, db.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.ExecContext(t.Context(), `UPDATE tracks SET title = 'x', artist = 'x', album = 'x', album_artist = 'x',
			genre = 'x', track_no = 99, disc_no = 99, year = 99, duration_ms = 1, tags_read = 0`)

		return err
	}))

	res := scan(t, db, root)
	assert.Equal(t, source.ScanResult{Updated: 4, Failed: 1, Errors: res.Errors}, res)
	assert.Equal(t, want, indexedTracks(t, db))
}

// TestRescanLargeFolder covers rescans of a folder of more tracks than one read of the index
// returns, among folders and files whose names start alike.
//
// Such names sort differently by name than by path. Each rescan finds every unchanged file's entry,
// so it reads no file again and removes no track. It removes only the tracks of the files that are
// gone, and adds the new file.
func TestRescanLargeFolder(t *testing.T) {
	t.Parallel()

	root := filepath.Join(t.TempDir(), "music")
	named := []string{
		"Album/01.flac", "Album (Deluxe)/01.flac", "Album (Deluxe)/02.flac", "Album.flac", "Album0/01.flac",
		"Album-live/01.flac", "a b/x.flac", "a/x.flac", "a.flac", "a0.flac", "a/b c/y.flac", "a/b/y.flac", "a/b.flac",
	}

	const many = 2*entryPage + 100

	files := make([]string, 0, len(named)+many)
	files = append(files, named...)

	for i := range many {
		files = append(files, fmt.Sprintf("Many/%04d.flac", i))
	}

	for _, rel := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))

		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
		require.NoError(t, os.WriteFile(path, []byte("audio"), 0o600))
	}

	db := newStore(t)
	scanner := New(db)
	scanner.reader = func(_ context.Context, dir *os.Root, queued job) (local.Track, error) {
		info, err := dir.Stat(queued.rel)
		if err != nil {
			return local.Track{}, err
		}

		return local.Track{
			Path: queued.path, Title: queued.rel, Codec: "flac", Size: info.Size(), ModTime: info.ModTime(),
		}, nil
	}

	res, err := scanner.Scan(t.Context(), []string{root})
	require.NoError(t, err)
	assert.Equal(t, source.ScanResult{Added: len(files)}, res)

	res, err = scanner.Scan(t.Context(), []string{root})
	require.NoError(t, err)
	assert.Equal(t, source.ScanResult{Unchanged: len(files)}, res)

	res, err = scanner.ScanDirs(t.Context(), root, []string{filepath.Join(root, "a"), filepath.Join(root, "Many")})
	require.NoError(t, err)
	assert.Equal(t, source.ScanResult{Unchanged: many + 4}, res)

	require.NoError(t, os.RemoveAll(filepath.Join(root, "Album (Deluxe)")))
	require.NoError(t, os.Remove(filepath.Join(root, "a.flac")))
	require.NoError(t, os.Remove(filepath.Join(root, "Many", "0500.flac")))
	require.NoError(t, os.WriteFile(filepath.Join(root, "Many", "0500a.flac"), []byte("audio"), 0o600))

	res, err = scanner.Scan(t.Context(), []string{root})
	require.NoError(t, err)
	assert.Equal(t, source.ScanResult{Added: 1, Removed: 4, Unchanged: len(files) - 4}, res)
	assert.Equal(t, len(files)-3, trackCount(t, db))
}

// TestMissingRootKeepsTracks covers a root that disappears, such as when a drive is unmounted,
// which is reported missing while its tracks stay in the library.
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

// TestUnreadableSubfolderBlocksPruning covers a subfolder the scanner cannot read, which is counted
// as a failure and whose tracks are not pruned.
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

	_, err := New(db).Scan(ctx, []string{root})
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

	// A nil folder makes the open panic.
	track, err := (&Scanner{}).read(t.Context(), nil, job{rel: "a.flac", path: "/music/a.flac"})

	require.ErrorIs(t, err, errPanic)
	require.ErrorContains(t, err, "/music/a.flac")
	assert.Equal(t, local.Track{}, track)
}
