// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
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

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// writeTagged writes a FLAC file with an artist, an album, and an album artist, creating its
// folder.
//
// Parameters:
//   - t: the test, failed when the file cannot be written.
//   - file: the file's path.
//   - artist: the artist, or "" for no tag.
//   - album: the album, or "" for no tag.
//   - albumArtist: the album artist, or "" for no tag.
func writeTagged(t *testing.T, file, artist, album, albumArtist string) {
	t.Helper()

	var comments []string

	for _, tag := range [][2]string{{"ARTIST", artist}, {"ALBUM", album}, {"ALBUMARTIST", albumArtist}} {
		if tag[1] != "" {
			comments = append(comments, tag[0]+"="+tag[1])
		}
	}

	require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o700))
	require.NoError(t, os.WriteFile(file, flacWithComments(comments...), 0o600))
}

// filedUnder returns the artist each indexed track is filed under, by file name.
//
// Parameters:
//   - t: the test.
//   - db: the index.
//
// Returns:
//   - map[string]string: the artists.
func filedUnder(t *testing.T, db *store.Store) map[string]string {
	t.Helper()

	filed := make(map[string]string)

	for _, track := range indexedTracks(t, db) {
		filed[filepath.Base(track.Path)] = track.ArtistRef()
	}

	return filed
}

// TestAlbumGroupArtist covers the artist an album's files without an album artist are filed under.
func TestAlbumGroupArtist(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		tags    map[string]string
		artists []string
		want    credit
	}{
		{name: "one artist", artists: []string{"Air", "Air"}, want: credit{name: "Air", key: "key Air"}},
		{name: "no artist", artists: []string{"", ""}, want: credit{}},
		{name: "an artist and none", artists: []string{"", "Air"}, want: credit{name: "Air", key: "key Air"}},
		{
			name: "guests", artists: []string{"ATB & Topic", "ATB", "ATB With F51", "ATB, York"},
			want: credit{name: "ATB", key: "key ATB"},
		},
		{
			name: "a longer name", artists: []string{"Heart", "Hearts of Space"},
			want: credit{name: "Various Artists", key: "Various Artists"},
		},
		{
			name: "a longer name in another script", artists: []string{"Sigur R", "Sigur Rós"},
			want: credit{name: "Various Artists", key: "Various Artists"},
		},
		{
			name: "several artists", artists: []string{"The Kinks", "The Searchers", "The Kinks & Friends"},
			want: credit{name: "Various Artists", key: "Various Artists"},
		},
		{
			name: "the other files' album artist", tags: map[string]string{"Eric Luttrell": "Luttrell, Eric"},
			artists: []string{"Luttrell", "Luttrell ft Molly"}, want: credit{name: "Eric Luttrell", key: "Luttrell, Eric"},
		},
		{
			name: "two album artists", tags: map[string]string{"Queen": "Queen", "ABBA": "ABBA"},
			artists: []string{"Blur", "Oasis"}, want: credit{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			group := albumGroup{tags: tt.tags, tracks: nil}
			for _, artist := range tt.artists {
				group.tracks = append(group.tracks, untagged{artist: credit{name: artist, key: "key " + artist}})
			}

			assert.Equal(t, tt.want, group.artist(catalog.DefaultArticles()))
		})
	}
}

// TestScanGroupsAlbums covers the albums a scan files under the artist their folder gives them:
//   - a compilation, which is one album.
//   - an artist's album with guests, which stays that artist's.
//   - a file without an album artist beside files with one.
//   - two folders with an album of the same title, which are told apart.
//   - files without an album, which are left alone.
func TestScanGroupsAlbums(t *testing.T) {
	t.Parallel()

	db, root := newStore(t), t.TempDir()

	writeTagged(t, filepath.Join(root, "Hits", "1.flac"), "The Kinks", "Hits", "")
	writeTagged(t, filepath.Join(root, "Hits", "2.flac"), "The Searchers", "Hits", "")
	writeTagged(t, filepath.Join(root, "ATB", "3.flac"), "ATB", "Next", "")
	writeTagged(t, filepath.Join(root, "ATB", "4.flac"), "ATB & Topic", "Next", "")
	writeTagged(t, filepath.Join(root, "Happy", "5.flac"), "Luttrell", "Happy", "Eric Luttrell")
	writeTagged(t, filepath.Join(root, "Happy", "6.flac"), "Luttrell", "Happy", "")
	writeTagged(t, filepath.Join(root, "Queen", "7.flac"), "Queen", "Hits", "")
	writeTagged(t, filepath.Join(root, "Loose", "8.flac"), "Blur", "", "")
	writeTagged(t, filepath.Join(root, "Loose", "9.flac"), "Oasis", "", "")

	res := scan(t, db, root)
	require.Equal(t, 9, res.Added, "%+v", res.Errors)

	want := map[string]string{
		"1.flac": "Various Artists", "2.flac": "Various Artists", "3.flac": "ATB", "4.flac": "ATB",
		"5.flac": "Eric Luttrell", "6.flac": "Eric Luttrell", "7.flac": "Queen", "8.flac": "Blur", "9.flac": "Oasis",
	}
	assert.Equal(t, want, filedUnder(t, db))

	// A scan that finds nothing changed still groups what an older index left apart.
	require.NoError(t, db.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.ExecContext(t.Context(), "UPDATE tracks SET filed_artist = '', filed_artist_key = ''")

		return err
	}))
	scan(t, db, root)
	assert.Equal(t, want, filedUnder(t, db))
}

// TestScanDirsGroupsAlbums covers an album whose files change while gofi watches the folder:
//   - a file alone by a second artist makes the album a compilation.
//   - the removal of that file gives the album back to its artist.
func TestScanDirsGroupsAlbums(t *testing.T) {
	t.Parallel()

	db, root := newStore(t), t.TempDir()
	first, second := filepath.Join(root, "Hits", "1.flac"), filepath.Join(root, "Hits", "2.flac")

	writeTagged(t, first, "The Kinks", "Hits", "")
	scan(t, db, root)
	assert.Equal(t, map[string]string{"1.flac": "The Kinks"}, filedUnder(t, db))

	writeTagged(t, second, "The Searchers", "Hits", "")

	_, err := New(db).ScanDirs(t.Context(), root, []string{second})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"1.flac": "Various Artists", "2.flac": "Various Artists"}, filedUnder(t, db))

	require.NoError(t, os.Remove(second))

	_, err = New(db).ScanDirs(t.Context(), root, []string{second})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"1.flac": "The Kinks"}, filedUnder(t, db))
}

// TestScanGroupsWhatItRead covers a scan that a stalled file stops, which still groups the albums of
// the files it read before.
func TestScanGroupsWhatItRead(t *testing.T) {
	t.Parallel()

	db, root := newStore(t), t.TempDir()
	stuck := filepath.Join(root, "Z", "3.flac")

	writeTagged(t, filepath.Join(root, "Hits", "1.flac"), "The Kinks", "Hits", "")
	writeTagged(t, filepath.Join(root, "Hits", "2.flac"), "The Searchers", "Hits", "")
	writeTagged(t, stuck, "Air", "Moon Safari", "")

	scanner := New(db)
	scanner.fileDeadline = 500 * time.Millisecond
	scanner.reader = stuckReader(t, scanner, stuck)

	res, err := scanner.Scan(t.Context(), []string{root})
	require.NoError(t, err)
	require.Equal(t, []string{root}, res.Missing)
	assert.Equal(t, map[string]string{"1.flac": "Various Artists", "2.flac": "Various Artists"}, filedUnder(t, db))
}

// TestRekeyGroups covers the key of the artist an album is filed under following the articles in
// force.
func TestRekeyGroups(t *testing.T) {
	t.Parallel()

	db, root := newStore(t), t.TempDir()
	writeTagged(t, filepath.Join(root, "Orb", "1.flac"), "The Orb", "Prism", "")
	writeTagged(t, filepath.Join(root, "Orb", "2.flac"), "The Orb, Gaudi", "Prism", "")
	scan(t, db, root)

	key := func() string {
		var key string
		require.NoError(t, db.Read().QueryRowContext(t.Context(), "SELECT who_key FROM albums").Scan(&key))

		return key
	}

	assert.Equal(t, "Orb", key())

	_, err := New(db).Rekey(t.Context(), nil)
	require.NoError(t, err)
	assert.Equal(t, "The Orb", key())
}

// TestRekeyCountsGroups covers the count of a re-key under which only the artist of a compilation
// sorts elsewhere, since no name of its tracks starts with the article.
func TestRekeyCountsGroups(t *testing.T) {
	t.Parallel()

	db, root := newStore(t), t.TempDir()
	writeTagged(t, filepath.Join(root, "Hits", "1.flac"), "Kinks", "Hits", "")
	writeTagged(t, filepath.Join(root, "Hits", "2.flac"), "Searchers", "Hits", "")
	scan(t, db, root)

	articles := append(catalog.DefaultArticles(), "Various")

	changed, err := New(db).Rekey(t.Context(), articles)
	require.NoError(t, err)
	assert.Equal(t, 2, changed)

	again, err := New(db).Rekey(t.Context(), articles)
	require.NoError(t, err)
	assert.Zero(t, again)
}
