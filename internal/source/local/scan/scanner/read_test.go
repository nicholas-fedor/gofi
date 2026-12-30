// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scanner

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/header"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local/index"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// errShare is the failure of a read from a share that is away.
var errShare = errors.New("stale file handle")

// gainTagged is the gain data of every fixture that has ReplayGain tags.
var gainTagged = audio.Gain{
	TrackGain: -7.10, TrackPeak: 0.988831, AlbumGain: -6.50, AlbumPeak: 0.999969,
	TrackGainKnown: true, TrackPeakKnown: true, AlbumGainKnown: true, AlbumPeakKnown: true,
}

// TestProbe covers reading a file's format for the scanner:
//   - a header it recognizes.
//   - a file that is not audio, which has no format and is no error.
//   - a canceled scan and a read failure, which are errors because the file may read on a later
//     scan.
func TestProbe(t *testing.T) {
	t.Parallel()

	open := func(t *testing.T, path string) *os.File {
		t.Helper()

		file, err := os.Open(path)
		require.NoError(t, err)
		t.Cleanup(func() { _ = file.Close() })

		return file
	}

	music := filepath.Join("..", "testdata", "music")
	angel := filepath.Join(music, "Massive Attack", "Mezzanine", "01 Angel.flac")

	format, err := probe(t.Context(), open(t, angel))
	require.NoError(t, err)
	assert.Equal(t, header.Info{Codec: "FLAC", BitDepth: 16, SampleRate: 44_100, InputRate: 0, Samples: 11_025}, format)

	format, err = probe(t.Context(), open(t, filepath.Join(music, "Loose", "notes.txt")))
	require.NoError(t, err)
	assert.Equal(t, header.Info{}, format)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = probe(ctx, open(t, angel))
	require.ErrorIs(t, err, context.Canceled)

	closed := open(t, angel)
	require.NoError(t, closed.Close())

	_, err = probe(t.Context(), closed)
	require.ErrorIs(t, err, os.ErrClosed)
}

// TestReadFailures covers the reads that fail a file. One file vanished before it was opened. The
// other has a header that cannot be read, which closes the file.
func TestReadFailures(t *testing.T) {
	t.Parallel()

	root := t.TempDir()

	dir, err := os.OpenRoot(root)
	require.NoError(t, err)

	defer dir.Close()

	missing := job{rel: "gone.flac", path: filepath.Join(root, "gone.flac"), existed: true, refresh: refresh{header: true}}

	_, err = readFile(t.Context(), dir, missing, nil)
	require.ErrorIs(t, err, os.ErrNotExist)

	_, err = refreshFile(t.Context(), dir, missing)
	require.ErrorIs(t, err, os.ErrNotExist)

	path := filepath.Join("..", "testdata", "music", "Massive Attack", "Mezzanine", "01 Angel.flac")

	file, err := os.Open(path)
	require.NoError(t, err)

	info, err := file.Stat()
	require.NoError(t, err)
	require.NoError(t, file.Close())

	_, err = readTrack(t.Context(), file, path, info, nil)
	require.ErrorIs(t, err, os.ErrClosed)
}

// awayFile is a file on a share that goes away once its stream header is read.
type awayFile struct {
	*bytes.Reader

	// closed is whether the file was closed.
	closed bool
}

// Close records that the file was closed.
//
// Returns:
//   - error: always nil.
func (f *awayFile) Close() error {
	f.closed = true

	return nil
}

// Read fails.
//
// Returns:
//   - int: always 0.
//   - error: the failure.
func (*awayFile) Read([]byte) (int, error) { return 0, errShare }

// TestReadTrackUnreadableTags covers a file whose header gives its length but whose tags cannot be
// read. The file fails, so it is not indexed without its tags, and it is closed.
func TestReadTrackUnreadableTags(t *testing.T) {
	t.Parallel()

	path := filepath.Join("..", "testdata", "music", "Massive Attack", "Mezzanine", "01 Angel.flac")

	data, err := os.ReadFile(path)
	require.NoError(t, err)

	info, err := os.Stat(path)
	require.NoError(t, err)

	file := &awayFile{Reader: bytes.NewReader(data), closed: false}

	_, err = readTrack(t.Context(), file, path, info, nil)
	require.ErrorIs(t, err, errShare)
	require.ErrorContains(t, err, path)
	assert.True(t, file.closed)
}

// TestRefreshUnreadableTags covers an unchanged file whose loudness and sort tags cannot be read.
// The file fails, so the index does not record those tags as read.
//
// The file is the process's own memory, a regular file on Linux that opens and has nothing to read
// at its start.
func TestRefreshUnreadableTags(t *testing.T) {
	t.Parallel()

	if runtime.GOOS != "linux" {
		t.Skip("needs /proc")
	}

	dir, err := os.OpenRoot("/proc/self")
	require.NoError(t, err)

	defer dir.Close()

	queued := job{rel: "mem", path: "/proc/self/mem", existed: true, refresh: refresh{header: false, tags: true}}

	_, err = refreshFile(t.Context(), dir, queued)
	require.ErrorIs(t, err, syscall.EIO)
}

// TestScanOggFLAC covers a scan of a FLAC file in Ogg without ffmpeg. The index has its tags, its format,
// and its length.
func TestScanOggFLAC(t *testing.T) {
	t.Parallel()

	db, root := newStore(t), t.TempDir()

	data, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "audio", "testdata", "flac-44k.oga"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(root, "Tone.oga"), data, 0o600))

	assert.Equal(t, source.ScanResult{Added: 1}, scan(t, db, root))

	track := byTitle(t, db, "Tone")
	assert.Equal(t, "gofi", track.Artist)
	assert.Equal(t, 3, track.TrackNo)
	assert.Equal(t, "flac", track.Codec, "the decoder is not the one its name suggests")
	assert.Equal(t, 500*time.Millisecond, track.Duration)
	assert.Equal(t, formatRow{codec: "FLAC", bitDepth: 16, sampleRate: 44_100, probed: true}, formatRows(t, db)["Tone"])
}

// TestScanMisnamedOgg covers files of other formats that are named as Ogg. They would play as
// Vorbis and fail. The scan reports them and indexes none.
func TestScanMisnamedOgg(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"vbr-art.mp3", "s16-44k.wav"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			db, root := newStore(t), t.TempDir()

			data, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "audio", "testdata", name))
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(filepath.Join(root, "Tone.ogg"), data, 0o600))

			res := scan(t, db, root)
			assert.Zero(t, res.Added)
			assert.Len(t, res.Errors, 1)
		})
	}
}

// gainLibrary copies the fixture tree to a temporary folder with the ReplayGain-tagged FLAC and the
// plain FLAC added under Gain/, and opens an empty store.
//
// Parameters:
//   - t: the test. It removes the folder and closes the store when it ends.
//
// Returns:
//   - *store.Store: the empty store.
//   - string: the root of the copied tree.
func gainLibrary(t *testing.T) (*store.Store, string) {
	t.Helper()

	db, root := newLibrary(t)

	require.NoError(t, os.MkdirAll(filepath.Join(root, "Gain"), 0o700))

	for _, name := range []string{"track.flac", "plain.flac"} {
		data, err := os.ReadFile(filepath.Join("..", "testdata", "gain", name))
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(root, "Gain", name), data, 0o600))
	}

	return db, root
}

// forgetGain puts the tracks of the index back to how a database indexed before gain data was
// recorded has them, with no gain data and the loudness tags not read.
//
// Parameters:
//   - t: the test, failed on a write error.
//   - db: the index.
func forgetGain(t *testing.T, db *store.Store) {
	t.Helper()

	require.NoError(t, db.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.ExecContext(t.Context(), `UPDATE tracks SET track_gain = NULL, track_peak = NULL,
			album_gain = NULL, album_peak = NULL, tags_read = 0`)

		return err
	}))
}

// unreadTags returns how many indexed tracks have not had their loudness and sort tags read.
//
// Parameters:
//   - t: the test, failed on a query error.
//   - db: the index.
//
// Returns:
//   - int: the count.
func unreadTags(t *testing.T, db *store.Store) int {
	t.Helper()

	var count int
	require.NoError(t, db.Read().QueryRowContext(t.Context(),
		"SELECT count(*) FROM tracks WHERE tags_read = 0").Scan(&count))

	return count
}

// TestScanReadsGain covers a first scan recording each file's gain data, and the catalog returning
// it with the track. The queue item made from that track has it too.
func TestScanReadsGain(t *testing.T) {
	t.Parallel()

	db, root := gainLibrary(t)

	res := scan(t, db, root)
	assert.Equal(t, 6, res.Added)
	assert.Equal(t, gainTagged, byTitle(t, db, "Gain").Gain)
	assert.Equal(t, audio.Gain{}, byTitle(t, db, "Plain").Gain)
	assert.Zero(t, unreadTags(t, db), "every read file has its loudness tags read")

	found, err := index.NewCatalog(db, testKey).Search(t.Context(), "Gain", catalog.KindAll, 10)
	require.NoError(t, err)
	require.Len(t, found.Tracks, 1)
	assert.Equal(t, gainTagged, queue.ItemOf(found.Tracks[0]).Gain)
}

// TestRescanBackfillsGain covers the first scan of tracks indexed before gain data was recorded.
//
// Each unchanged file has only its loudness tags read, once. The file counts as unchanged and its
// other tags in the index are untouched, even one edited there since. A file that lacks both its
// format and its gain data has both read in the same pass.
func TestRescanBackfillsGain(t *testing.T) {
	t.Parallel()

	db, root := gainLibrary(t)
	scan(t, db, root)

	forgetGain(t, db)
	require.NoError(t, db.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.ExecContext(t.Context(), "UPDATE tracks SET title = 'Gain (edited)' WHERE title = 'Gain'")

		return err
	}))

	res := scan(t, db, root)
	assert.Equal(t, source.ScanResult{Unchanged: 6, Failed: 1, Errors: res.Errors}, res, "only the broken file fails")
	assert.Equal(t, gainTagged, byTitle(t, db, "Gain (edited)").Gain, "the other tags are not read again")
	assert.Equal(t, audio.Gain{}, byTitle(t, db, "Plain").Gain)
	assert.Zero(t, unreadTags(t, db), "a file without loudness tags counts as read too")

	forgetGain(t, db)
	forget(t, db)

	res = scan(t, db, root)
	assert.Equal(t, source.ScanResult{Unchanged: 6, Failed: 1, Errors: res.Errors}, res)
	assert.Equal(t, gainTagged, byTitle(t, db, "Gain (edited)").Gain)
	assert.Equal(t, formatRow{codec: "FLAC", bitDepth: 16, sampleRate: 44_100, probed: true},
		formatRows(t, db)["Gain (edited)"])
	assert.Zero(t, unreadTags(t, db))
}

// sortLibrary copies the sort tag fixtures into a new library folder, beside the library's other
// files.
//
// Parameters:
//   - t: the test. It removes the folder and closes the store when it ends.
//
// Returns:
//   - *store.Store: the empty store.
//   - string: the root of the copied tree.
func sortLibrary(t *testing.T) (*store.Store, string) {
	t.Helper()

	db, root := newLibrary(t)

	require.NoError(t, os.MkdirAll(filepath.Join(root, "Sort"), 0o700))

	for _, name := range []string{"tagged.flac", "tagged.mp3", "plain.flac"} {
		data, err := os.ReadFile(filepath.Join("..", "testdata", "sort", name))
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(root, "Sort", name), data, 0o600))
	}

	return db, root
}

// sortColumns returns the sort tags and the keys the index keeps for a file of the sort folder. The
// sort tags of the title, the artist, the album, and the album's artist come first and then the
// four keys in the same order.
//
// Parameters:
//   - t: the test, failed on a query error.
//   - db: the index.
//   - name: the file's name.
//
// Returns:
//   - []string: the eight columns.
func sortColumns(t *testing.T, db *store.Store, name string) []string {
	t.Helper()

	columns := make([]string, 8)
	targets := make([]any, len(columns))

	for i := range columns {
		targets[i] = &columns[i]
	}

	require.NoError(t, db.Read().QueryRowContext(t.Context(), `
		SELECT title_sort, artist_sort, album_sort, album_artist_sort, title_key, artist_key, album_key,
			album_artist_key
		FROM tracks WHERE CAST(path AS TEXT) LIKE ?`,
		"%"+filepath.FromSlash("/Sort/")+name).Scan(targets...))

	return columns
}

// wantSorted returns the sort columns each fixture gives.
//
// The FLAC has all four sort tags, and its keys are the tags. The MP3 lacks a sort tag for the
// album's artist, whose key skips the article of The Band. The plain FLAC has no sort tags, so each
// of its keys skips its name's article.
//
// Returns:
//   - map[string][]string: the sort tags and then the keys of each file, by file name.
func wantSorted() map[string][]string {
	return map[string][]string{
		"tagged.flac": {
			"Long Day", "Band, The", "Night Out", "Band, The", "Long Day", "Band, The", "Night Out", "Band, The",
		},
		"tagged.mp3": {"Long Day", "Band, The", "Night Out", "", "Long Day", "Band, The", "Night Out", "Band"},
		"plain.flac": {"", "", "", "", "Long Day", "Band", "Night Out", "Band"},
	}
}

// TestScanReadsSortNames covers a first scan recording each file's sort tags and the keys its
// names sort under.
func TestScanReadsSortNames(t *testing.T) {
	t.Parallel()

	db, root := sortLibrary(t)
	scan(t, db, root)

	for name, want := range wantSorted() {
		assert.Equal(t, want, sortColumns(t, db, name), name)
	}
}

// TestScanRefreshesSortNames covers a scan over an index made before sort tags were recorded, whose
// keys are the names themselves. The scan reads the tags of the unchanged files again and records
// their sort tags and keys.
func TestScanRefreshesSortNames(t *testing.T) {
	t.Parallel()

	db, root := sortLibrary(t)
	scan(t, db, root)

	require.NoError(t, db.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.ExecContext(t.Context(), `UPDATE tracks SET title_sort = '', artist_sort = '',
			album_sort = '', album_artist_sort = '', title_key = title, artist_key = artist, album_key = album,
			album_artist_key = album_artist, tags_read = 0`)

		return err
	}))

	res := scan(t, db, root)
	assert.Zero(t, res.Added+res.Updated, "the files are unchanged")
	assert.Zero(t, unreadTags(t, db), "every file has its tags read")

	for name, want := range wantSorted() {
		assert.Equal(t, want, sortColumns(t, db, name), name)
	}
}
