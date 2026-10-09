// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// indexRow is a track row a test writes straight into the index, with full control over the
// tags, numbers and change times that listings group and sort by.
type indexRow struct {
	// path is the file path, or the stored path of a remote song.
	path string
	// title, artist, album, albumArtist and genre are the tags.
	title, artist, album, albumArtist, genre string
	// sourceID is the remote source, or 0 for a local file.
	sourceID int64
	// mtime is the change time in nanoseconds, which orders recently added albums.
	mtime int64
	// durationMS is the length in milliseconds.
	durationMS int64
	// discNo, trackNo and year are the numbers.
	discNo, trackNo, year int
}

// testKey is the source key the tests give the catalog. It differs from the key gofi registers
// local files under, which shows the catalog carries the key it is given.
const testKey = "files"

// newLibrary copies the fixture tree to a temporary folder and opens an empty store.
//
// Parameters:
//   - t: the test, which owns the folder and the store.
//
// Returns:
//   - *store.Store: the empty store.
//   - string: the root of the copied fixture tree.
func newLibrary(t *testing.T) (*store.Store, string) {
	t.Helper()

	root := filepath.Join(t.TempDir(), "music")
	require.NoError(t, os.CopyFS(root, os.DirFS(filepath.Join("testdata", "music"))))

	return newStore(t), root
}

// newStore opens an empty store in a temporary folder and closes it when the test ends.
//
// Parameters:
//   - tb: the test or benchmark, which owns the folder and the store.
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

// insertRows writes rows into the index in one transaction, through the same triggers that
// keep the full-text index current for scans.
//
// Parameters:
//   - tb: the test or benchmark, failed on a write error.
//   - db: the store to write to.
//   - rows: the rows to write.
func insertRows(tb testing.TB, db *store.Store, rows []indexRow) {
	tb.Helper()

	require.NoError(tb, db.Write(tb.Context(), func(tx *sql.Tx) error {
		stmt, err := tx.PrepareContext(tb.Context(), `INSERT INTO tracks
			(root, path, size, mtime, codec, title, artist, album, album_artist, genre, disc_no,
			 track_no, year, duration_ms, source_id, ref)
			VALUES (?, ?, 1, ?, 'flac', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
		if err != nil {
			return err
		}

		defer stmt.Close()

		for i := range rows {
			row := &rows[i]

			// A remote song's ref is its ID on the server, the last part of its stored path.
			ref := ""
			if row.sourceID != 0 {
				ref = filepath.Base(row.path)
			}

			_, err = stmt.ExecContext(tb.Context(), filepath.Dir(row.path), []byte(row.path), row.mtime, row.title,
				row.artist, row.album, row.albumArtist, row.genre, row.discNo, row.trackNo, row.year,
				row.durationMS, row.sourceID, ref)
			if err != nil {
				return err
			}
		}

		return nil
	}))
}

// scan runs one full scan of roots against db and fails the test on a scan error.
//
// Parameters:
//   - t: the test, failed on a scan error.
//   - db: the store the scan writes to.
//   - roots: the folders to scan.
//
// Returns:
//   - Result: what the scan found.
func scan(t *testing.T, db *store.Store, roots ...string) Result {
	t.Helper()

	res, err := NewScanner(db).Scan(t.Context(), roots)
	require.NoError(t, err)

	return res
}

// indexedTracks returns every track the index holds, local and remote, by path.
//
// Parameters:
//   - t: the test, failed on a query error.
//   - db: the index.
//
// Returns:
//   - []Track: the tracks.
func indexedTracks(t *testing.T, db *store.Store) []Track {
	t.Helper()

	rows, err := db.Read().QueryContext(t.Context(), "SELECT "+trackColumns+" FROM tracks t ORDER BY t.path")
	require.NoError(t, err)

	tracks, err := collectTracks(rows)
	require.NoError(t, err)

	return tracks
}

// catalogRows returns a small index: albums whose change times tie and whose artists come from
// album artist tags or track artist tags, an album with a guest artist and a bonus disc, an
// album without an artist, tracks without an album, CJK names, and remote songs that copy local
// albums.
//
// Returns:
//   - []indexRow: the rows, local and remote.
func catalogRows() []indexRow {
	return []indexRow{
		// Mezzanine is filed under its album artist. One track has a guest, and a second disc
		// carries a later year.
		{
			path: "/music/Massive Attack/Mezzanine/1-03 Teardrop.flac", title: "Teardrop",
			artist: "Massive Attack", album: "Mezzanine", albumArtist: "Massive Attack",
			genre: "Trip Hop", mtime: 300, durationMS: 330_000, discNo: 1, trackNo: 3, year: 1998,
		},
		{
			path:  "/music/Massive Attack/Mezzanine/2-01 Angel (Mad Professor Remix).flac",
			title: "Angel (Mad Professor Remix)", artist: "Massive Attack", album: "Mezzanine",
			albumArtist: "Massive Attack", genre: "Trip Hop", mtime: 300, durationMS: 400_000,
			discNo: 2, trackNo: 1, year: 2019,
		},
		{
			path: "/music/Massive Attack/Mezzanine/1-02 Black Milk.flac", title: "Black Milk",
			artist: "Massive Attack feat. Elizabeth Fraser", album: "Mezzanine",
			albumArtist: "Massive Attack", genre: "Trip Hop", mtime: 400, durationMS: 380_000,
			discNo: 1, trackNo: 2, year: 1998,
		},
		{
			path: "/music/Massive Attack/Mezzanine/1-01 Angel.flac", title: "Angel",
			artist: "Massive Attack", album: "Mezzanine", albumArtist: "Massive Attack",
			genre: "Trip Hop", mtime: 300, durationMS: 380_000, discNo: 1, trackNo: 1, year: 1998,
		},
		// Protection and Blue Lines last changed at the same time, so their titles order them.
		// Blue Lines has no album artist, so it is filed under its track artist.
		{
			path: "/music/Massive Attack/Protection/01 Protection.flac", title: "Protection",
			artist: "Massive Attack", album: "Protection", albumArtist: "Massive Attack",
			mtime: 200, durationMS: 470_000, discNo: 1, trackNo: 1, year: 1994,
		},
		{
			path: "/music/Massive Attack/Blue Lines/02 One Love.flac", title: "One Love",
			artist: "Massive Attack", album: "Blue Lines", mtime: 190, durationMS: 288_000,
			discNo: 1, trackNo: 2, year: 1991,
		},
		{
			path: "/music/Massive Attack/Blue Lines/01 Safe from Harm.flac", title: "Safe from Harm",
			artist: "Massive Attack", album: "Blue Lines", mtime: 200, durationMS: 316_000,
			discNo: 1, trackNo: 1, year: 1991,
		},
		{
			path: "/music/YOASOBI/THE BOOK/01 夜に駆ける.flac", title: "夜に駆ける", artist: "YOASOBI",
			album: "THE BOOK", albumArtist: "YOASOBI", genre: "J-Pop", mtime: 150,
			durationMS: 261_000, discNo: 1, trackNo: 1, year: 2021,
		},
		{
			path: "/music/宇多田ヒカル/First Love/01 Automatic.flac", title: "Automatic",
			artist: "宇多田ヒカル", album: "First Love", albumArtist: "宇多田ヒカル", mtime: 120,
			durationMS: 306_000, discNo: 1, trackNo: 1, year: 1999,
		},
		{
			path: "/music/Björk/Homogenic/02 Jóga.ogg", title: "Jóga", artist: "Björk",
			album: "Homogenic", mtime: 100, durationMS: 305_000, trackNo: 2, year: 1997,
		},
		// Demos has no artist at all, and without track numbers its paths order its tracks.
		{path: "/music/Demos/b.wav", title: "b", album: "Demos", mtime: 50, durationMS: 1_000},
		{path: "/music/Demos/a.wav", title: "a", album: "Demos", mtime: 50, durationMS: 2_000},
		// Tracks without an album belong to no album, even the most recently changed one.
		{path: "/music/Loose/untagged.wav", title: "untagged", mtime: 900, durationMS: 1_000},
		{
			path: "/music/Loose/jam.flac", title: "Jam Session", artist: "Session Band", mtime: 40,
			durationMS: 60_000, year: 2020,
		},
		// Remote songs share the index but never reach the catalog, though they are the newest.
		{
			path: "source:3/r1", title: "Angel", artist: "Massive Attack", album: "Mezzanine",
			albumArtist: "Massive Attack", sourceID: 3, mtime: 1_000, durationMS: 380_000,
			discNo: 1, trackNo: 1, year: 1998,
		},
		{
			path: "source:3/r2", title: "One Love", artist: "Massive Attack", album: "Blue Lines",
			sourceID: 3, mtime: 1_000, durationMS: 288_000, discNo: 1, trackNo: 2, year: 1991,
		},
		{
			path: "source:3/r3", title: "Remote Song", artist: "Remote Band", album: "Remote Album",
			albumArtist: "Remote Band", sourceID: 3, mtime: 1_001, durationMS: 1_000,
		},
		{
			path: "source:3/r4", title: "夜に駆ける", artist: "YOASOBI", album: "THE BOOK",
			albumArtist: "YOASOBI", sourceID: 3, mtime: 1_002, durationMS: 261_000,
		},
	}
}

// catalogAlbums returns the local albums of [catalogRows] by title, as the catalog lists them.
//
// Returns:
//   - map[string]sources.Album: the albums by title.
func catalogAlbums() map[string]sources.Album {
	return map[string]sources.Album{
		"Mezzanine": {
			Source: testKey, Ref: "Massive Attack\x1fMezzanine", Title: "Mezzanine",
			Artist: "Massive Attack", Year: 2019, Tracks: 4, Duration: 1_490 * time.Second,
		},
		"Blue Lines": {
			Source: testKey, Ref: "Massive Attack\x1fBlue Lines", Title: "Blue Lines",
			Artist: "Massive Attack", Year: 1991, Tracks: 2, Duration: 604 * time.Second,
		},
		"Protection": {
			Source: testKey, Ref: "Massive Attack\x1fProtection", Title: "Protection",
			Artist: "Massive Attack", Year: 1994, Tracks: 1, Duration: 470 * time.Second,
		},
		"THE BOOK": {
			Source: testKey, Ref: "YOASOBI\x1fTHE BOOK", Title: "THE BOOK", Artist: "YOASOBI",
			Year: 2021, Tracks: 1, Duration: 261 * time.Second,
		},
		"First Love": {
			Source: testKey, Ref: "宇多田ヒカル\x1fFirst Love", Title: "First Love", Artist: "宇多田ヒカル",
			Year: 1999, Tracks: 1, Duration: 306 * time.Second,
		},
		"Homogenic": {
			Source: testKey, Ref: "Björk\x1fHomogenic", Title: "Homogenic", Artist: "Björk",
			Year: 1997, Tracks: 1, Duration: 305 * time.Second,
		},
		"Demos": {
			Source: testKey, Ref: "\x1fDemos", Title: "Demos", Artist: "", Year: 0, Tracks: 2,
			Duration: 3 * time.Second,
		},
	}
}

// fixtureCatalog returns a catalog over an index holding [catalogRows].
//
// Parameters:
//   - t: the test, which owns the store.
//
// Returns:
//   - *Catalog: the catalog.
func fixtureCatalog(t *testing.T) *Catalog {
	t.Helper()

	db := newStore(t)
	insertRows(t, db, catalogRows())

	return NewCatalog(db, testKey)
}

// albumTitles returns the titles of albums in order, or nil when there are none.
//
// Parameters:
//   - albums: the albums.
//
// Returns:
//   - []string: the titles.
func albumTitles(albums []sources.Album) []string {
	if len(albums) == 0 {
		return nil
	}

	titles := make([]string, 0, len(albums))
	for _, album := range albums {
		titles = append(titles, album.Title)
	}

	return titles
}

// trackRefs returns the refs of tracks in order, or nil when there are none.
//
// Parameters:
//   - tracks: the tracks.
//
// Returns:
//   - []string: the refs.
func trackRefs(tracks []sources.Track) []string {
	if len(tracks) == 0 {
		return nil
	}

	refs := make([]string, 0, len(tracks))
	for _, track := range tracks {
		refs = append(refs, track.Ref)
	}

	return refs
}
