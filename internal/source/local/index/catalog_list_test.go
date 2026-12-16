// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package index

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// listOrder lists the paths of the listing tests' index in the order of the track listing, by
// each track's own artist. In that order, Black Milk, whose artist is Massive Attack feat.
// Elizabeth Fraser, follows every track of Massive Attack. It is not listed with Mezzanine, the
// album it is filed under. The tracks without an artist come last.
var listOrder = []string{
	"/music/AIR/Talkie Walkie/01 Venus.flac",
	"/music/air/Moon Safari/01 La femme d'argent.flac",
	"/music/Björk/Homogenic/02 Jóga.ogg",
	"/music/Massive Attack/Blue Lines/01 Safe from Harm.flac",
	"/music/Massive Attack/Blue Lines/02 One Love.flac",
	"/music/Massive Attack/Mezzanine/1-01 Angel.flac",
	"/music/Massive Attack/Mezzanine/1-03 Teardrop.flac",
	"/music/Massive Attack/Mezzanine/2-01 Angel (Mad Professor Remix).flac",
	"/music/Massive Attack/Protection/01 Protection.flac",
	"/music/Massive Attack/Mezzanine/1-02 Black Milk.flac",
	"/music/Loose/jam.flac",
	"/music/YOASOBI/THE BOOK/01 夜に駆ける.flac",
	"/music/宇多田ヒカル/First Love/01 Automatic.flac",
	"/music/Loose/untagged.wav",
	"/music/Demos/a.wav",
	"/music/Demos/b.wav",
}

// TestCatalogArtists covers paging through the local album artists:
//   - the order by name ignoring case and then by the exact name.
//   - the album counts.
//   - the listing's total on every page.
//   - short and empty pages at and past the end.
//   - the artists left out: a guest artist, an artist without albums, and an album without any
//     artist.
func TestCatalogArtists(t *testing.T) {
	t.Parallel()

	lib := listCatalog(t)

	// artists are the artists of the catalog by name, as it lists them.
	artists := map[string]catalog.Artist{}
	for name, albums := range map[string]int{
		"AIR": 1, "air": 1, "Björk": 1, "Massive Attack": 3, "YOASOBI": 1, "宇多田ヒカル": 1,
	} {
		artists[name] = catalog.Artist{Source: testKey, Ref: name, Name: name, Albums: albums}
	}

	// tests lists each query and the names of the page it should return.
	tests := []struct {
		// name names the case.
		name string
		// want lists the names of the page, in order.
		want []string
		// query is the page to request.
		query catalog.ListQuery
	}{
		{
			name:  "whole listing",
			query: catalog.ListQuery{Offset: 0, Limit: 100},
			want:  []string{"AIR", "air", "Björk", "Massive Attack", "YOASOBI", "宇多田ヒカル"},
		},
		{name: "first page", query: catalog.ListQuery{Offset: 0, Limit: 2}, want: []string{"AIR", "air"}},
		{
			name:  "middle page",
			query: catalog.ListQuery{Offset: 2, Limit: 2},
			want:  []string{"Björk", "Massive Attack"},
		},
		{name: "short last page", query: catalog.ListQuery{Offset: 5, Limit: 2}, want: []string{"宇多田ヒカル"}},
		{name: "offset at the end", query: catalog.ListQuery{Offset: 6, Limit: 2}, want: nil},
		{name: "offset past the end", query: catalog.ListQuery{Offset: 50, Limit: 2}, want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			page, err := lib.Artists(t.Context(), catalog.ArtistQuery{Offset: tt.query.Offset, Limit: tt.query.Limit})
			require.NoError(t, err)
			assert.Equal(t, 6, page.Total)

			var names []string
			for _, artist := range page.Items {
				names = append(names, artist.Name)
				assert.Equal(t, artists[artist.Name], artist)
			}

			assert.Equal(t, tt.want, names)
		})
	}
}

// TestCatalogArtistOrders covers the artist listing in each order, either way: by name, A to Z
// and exactly the other way; by album count, the most first, or the fewest; and by the latest
// change to any file of an artist's albums, newest first, or oldest. Names break the ties.
func TestCatalogArtistOrders(t *testing.T) {
	t.Parallel()

	lib := listCatalog(t)

	// latest maps each artist to its latest file change. An artist is the album artist of an
	// album, or its track artist when it has none.
	latest := map[string]int64{}
	for _, row := range listRows() {
		who := row.albumArtist
		if who == "" {
			who = row.artist
		}

		if row.album != "" && who != "" {
			latest[who] = max(latest[who], row.mtime)
		}
	}

	names := func(sort catalog.ArtistSort, reversed bool) []string {
		page, err := lib.Artists(t.Context(), catalog.ArtistQuery{Offset: 0, Limit: 100, Sort: sort, Reversed: reversed})
		require.NoError(t, err)

		listed := make([]string, 0, len(page.Items))
		for _, artist := range page.Items {
			listed = append(listed, artist.Name)
		}

		return listed
	}

	byName := names(catalog.ArtistName, false)
	require.Len(t, byName, len(latest))

	backward := names(catalog.ArtistName, true)
	slices.Reverse(backward)
	assert.Equal(t, byName, backward, "Z to A is A to Z the other way")

	byAlbums := names(catalog.ArtistAlbums, false)
	assert.Equal(t, "Massive Attack", byAlbums[0], "the most albums first")
	assert.Equal(t, []string{"AIR", "air"}, byName[:2], "ties by name")

	fewest := names(catalog.ArtistAlbums, true)
	assert.Equal(t, "Massive Attack", fewest[len(fewest)-1], "the fewest albums first")

	for _, reversed := range []bool{false, true} {
		byAdded := names(catalog.ArtistAdded, reversed)
		require.Len(t, byAdded, len(latest))

		for i := 1; i < len(byAdded); i++ {
			before, after := latest[byAdded[i-1]], latest[byAdded[i]]
			if reversed {
				assert.LessOrEqual(t, before, after, "oldest first at %d", i)
			} else {
				assert.GreaterOrEqual(t, before, after, "newest first at %d", i)
			}
		}
	}
}

// TestCatalogSortKeys covers the names the listings sort by. A name sorts under its sort tag, or
// else without a leading article. The Beatles sort under B. Beethoven sorts under B too, by his
// sort tag. Artists, albums by name and by artist, and tracks by title follow the rule.
func TestCatalogSortKeys(t *testing.T) {
	t.Parallel()

	beethoven := catalog.SortNames{Title: "", Artist: "Beethoven, Ludwig van", Album: "", AlbumArtist: ""}
	db := newStore(t)
	insertRows(t, db, []indexRow{
		{path: "/m/1.flac", title: "A Day in the Life", artist: "The Beatles", album: "The White Album", mtime: 1},
		{path: "/m/2.flac", title: "Clocks", artist: "Coldplay", album: "A Rush of Blood", mtime: 1},
		{path: "/m/3.flac", title: "Für Elise", artist: "Ludwig van Beethoven", album: "Bagatelles", mtime: 1, sorts: beethoven},
		{path: "/m/4.flac", title: "Angie", artist: "ABBA", album: "Arrival", mtime: 1},
	})

	lib := NewCatalog(db, testKey)

	artists, err := lib.Artists(t.Context(), catalog.ArtistQuery{Offset: 0, Limit: 10, Sort: catalog.ArtistName})
	require.NoError(t, err)

	names := make([]string, 0, len(artists.Items))
	for _, artist := range artists.Items {
		names = append(names, artist.Name)
	}

	assert.Equal(t, []string{"ABBA", "The Beatles", "Ludwig van Beethoven", "Coldplay"}, names)

	byName, err := lib.Albums(t.Context(), catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 10, Sort: catalog.SortName})
	require.NoError(t, err)
	assert.Equal(t, []string{"Arrival", "Bagatelles", "A Rush of Blood", "The White Album"}, albumTitles(byName.Items))

	byArtist, err := lib.Albums(t.Context(), catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 10, Sort: catalog.SortArtist})
	require.NoError(t, err)
	assert.Equal(t, []string{"Arrival", "The White Album", "Bagatelles", "A Rush of Blood"}, albumTitles(byArtist.Items))

	tracks, err := lib.Tracks(t.Context(), catalog.TrackQuery{Offset: 0, Limit: 10, Sort: catalog.TrackTitle})
	require.NoError(t, err)
	assert.Equal(t, []string{"/m/4.flac", "/m/2.flac", "/m/1.flac", "/m/3.flac"}, trackRefs(tracks.Items))
}

// TestCatalogArtistsSelectAlbums covers the ref of each listed artist selecting its albums
// through [Catalog.Albums], as many as the artist's album count.
func TestCatalogArtistsSelectAlbums(t *testing.T) {
	t.Parallel()

	lib := listCatalog(t)

	page, err := lib.Artists(t.Context(), catalog.ArtistQuery{Offset: 0, Limit: 100})
	require.NoError(t, err)
	require.NotEmpty(t, page.Items)

	for _, artist := range page.Items {
		albums, err := lib.Albums(t.Context(), catalog.AlbumQuery{Artist: artist.Ref, Offset: 0, Limit: 100})
		require.NoError(t, err)
		assert.Equal(t, artist.Albums, albums.Total, "albums of %q", artist.Name)
		assert.Len(t, albums.Items, artist.Albums, "albums of %q", artist.Name)
	}
}

// TestCatalogTracks covers paging through every local track:
//   - the order by each track's own artist, album, disc, track number and path.
//   - the listing's total on every page.
//   - short and empty pages at and past the end.
//
// A track is listed even when it lacks an album, an artist or both.
func TestCatalogTracks(t *testing.T) {
	t.Parallel()

	lib := listCatalog(t)

	// tests lists each query and the paths of the page it should return.
	tests := []struct {
		// name names the case.
		name string
		// want lists the refs of the page, in order.
		want []string
		// query is the page to request.
		query catalog.ListQuery
	}{
		{name: "whole listing", query: catalog.ListQuery{Offset: 0, Limit: 100}, want: listOrder},
		{name: "first page", query: catalog.ListQuery{Offset: 0, Limit: 5}, want: listOrder[:5]},
		{name: "middle page", query: catalog.ListQuery{Offset: 5, Limit: 5}, want: listOrder[5:10]},
		{name: "short last page", query: catalog.ListQuery{Offset: 15, Limit: 5}, want: listOrder[15:]},
		{name: "offset at the end", query: catalog.ListQuery{Offset: 16, Limit: 5}, want: nil},
		{name: "offset past the end", query: catalog.ListQuery{Offset: 50, Limit: 5}, want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			page, err := lib.Tracks(t.Context(), catalog.TrackQuery{Offset: tt.query.Offset, Limit: tt.query.Limit})
			require.NoError(t, err)
			assert.Equal(t, tt.want, trackRefs(page.Items))
			assert.Equal(t, len(listOrder), page.Total)
		})
	}
}

// TestCatalogTrackOrders covers the track listing in each order, either way: every track listed
// once, each next to the one before it in the order's direction, names compared ignoring case,
// and the tracks missing what the order sorts by last both ways. Ties fall to the path.
func TestCatalogTrackOrders(t *testing.T) {
	t.Parallel()

	lib := listCatalog(t)

	// rows maps each listed track's path to its row, which has the change time and the length.
	rows := map[string]indexRow{}
	for _, row := range listRows() {
		rows[row.path] = row
	}

	articles := catalog.DefaultArticles()

	// keys holds what each order compares a track by, and whether the track lacks it. A name
	// compares by the key it sorts under.
	keys := map[catalog.TrackSort]func(track *catalog.Track) (string, int64, bool){
		catalog.TrackTitle: func(track *catalog.Track) (string, int64, bool) {
			return strings.ToLower(articles.SortKey(track.Title, "")), 0, track.Title == ""
		},
		catalog.TrackAlbum: func(track *catalog.Track) (string, int64, bool) {
			return strings.ToLower(articles.SortKey(track.Album, "")), 0, track.Album == ""
		},
		catalog.TrackAdded: func(track *catalog.Track) (string, int64, bool) {
			return "", -rows[track.Ref].mtime, false
		},
		catalog.TrackLength: func(track *catalog.Track) (string, int64, bool) {
			return "", rows[track.Ref].durationMS, rows[track.Ref].durationMS == 0
		},
	}

	for sort, key := range keys {
		for _, reversed := range []bool{false, true} {
			page, err := lib.Tracks(t.Context(), catalog.TrackQuery{
				Offset: 0, Limit: 100, Sort: sort, Reversed: reversed,
			})
			require.NoError(t, err)
			require.ElementsMatch(t, listOrder, trackRefs(page.Items), "%s every track once", sort)

			for i := 1; i < len(page.Items); i++ {
				prevName, prevValue, prevMissing := key(&page.Items[i-1])
				name, value, missing := key(&page.Items[i])

				if prevMissing || missing {
					assert.False(t, prevMissing && !missing, "%s reversed %t: missing last at %d", sort, reversed, i)

					continue
				}

				step := cmp.Or(strings.Compare(prevName, name), cmp.Compare(prevValue, value))
				if reversed {
					step = -step
				}

				assert.LessOrEqual(t, step, 0, "%s reversed %t: in order at %d", sort, reversed, i)
			}
		}
	}

	byArtist, err := lib.Tracks(t.Context(), catalog.TrackQuery{
		Offset: 0, Limit: 100, Sort: catalog.TrackArtist, Reversed: true,
	})
	require.NoError(t, err)
	assert.Equal(t, "/music/宇多田ヒカル/First Love/01 Automatic.flac", byArtist.Items[0].Ref, "artists Z to A")
	assert.Equal(t, []string{"/music/Demos/a.wav", "/music/Demos/b.wav"}, trackRefs(byArtist.Items[len(byArtist.Items)-2:]),
		"the tracks without an artist last")
}

// TestCatalogTracksFields covers the tags a listed track has:
//   - the catalog's key.
//   - the file path as the ref.
//   - the track's own artist rather than the album artist it is filed under.
//   - the album artist it is filed under as its artist ref, as the Artists view lists it.
//   - the ref of the album it is filed under.
//   - its genre, disc and track number.
//   - the format its header declares.
func TestCatalogTracksFields(t *testing.T) {
	t.Parallel()

	page, err := listCatalog(t).Tracks(t.Context(), catalog.TrackQuery{Offset: 9, Limit: 1})
	require.NoError(t, err)
	assert.Equal(t, catalog.Page[catalog.Track]{Items: []catalog.Track{{
		Source:    testKey,
		Ref:       "/music/Massive Attack/Mezzanine/1-02 Black Milk.flac",
		Title:     "Black Milk",
		Artist:    "Massive Attack feat. Elizabeth Fraser",
		ArtistRef: "Massive Attack",
		Album:     "Mezzanine",
		AlbumRef:  "Massive Attack\x1fMezzanine",
		Genre:     "Trip Hop",
		Format:    audio.Format{Codec: "FLAC", BitDepth: 24, SampleRate: 96_000},
		Year:      1998,
		Disc:      1,
		Number:    2,
		Duration:  380 * time.Second,
	}}, Total: len(listOrder)}, page)
}

// TestCatalogListEmpty covers the listings of an empty index: an empty first page and an empty
// page past the end, both with a total of zero.
func TestCatalogListEmpty(t *testing.T) {
	t.Parallel()

	lib := NewCatalog(newStore(t), testKey)

	for _, offset := range []int{0, 10} {
		query := catalog.ListQuery{Offset: offset, Limit: 10}

		artists, err := lib.Artists(t.Context(), catalog.ArtistQuery{Offset: query.Offset, Limit: query.Limit})
		require.NoError(t, err)
		assert.Equal(t, catalog.Page[catalog.Artist]{Items: nil, Total: 0}, artists, "artists at %d", offset)

		tracks, err := lib.Tracks(t.Context(), catalog.TrackQuery{Offset: query.Offset, Limit: query.Limit})
		require.NoError(t, err)
		assert.Empty(t, tracks.Items, "tracks at %d", offset)
		assert.Zero(t, tracks.Total, "tracks at %d", offset)
	}
}

// TestCatalogListBadQuery covers refusing a page that no listing has, before any query runs.
func TestCatalogListBadQuery(t *testing.T) {
	t.Parallel()

	lib := listCatalog(t)

	// tests lists each query that should be refused.
	tests := []struct {
		// name names the case.
		name string
		// query is the page to request.
		query catalog.ListQuery
	}{
		{name: "negative offset", query: catalog.ListQuery{Offset: -1, Limit: 10}},
		{name: "zero limit", query: catalog.ListQuery{Offset: 0, Limit: 0}},
		{name: "negative limit", query: catalog.ListQuery{Offset: 5, Limit: -1}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			artists, err := lib.Artists(t.Context(), catalog.ArtistQuery{Offset: tt.query.Offset, Limit: tt.query.Limit})
			require.ErrorIs(t, err, catalog.ErrBadListQuery)
			assert.Empty(t, artists.Items)

			tracks, err := lib.Tracks(t.Context(), catalog.TrackQuery{Offset: tt.query.Offset, Limit: tt.query.Limit})
			require.ErrorIs(t, err, catalog.ErrBadListQuery)
			assert.Empty(t, tracks.Items)
		})
	}
}

// TestCatalogListClosedStore covers reporting a query failure from every listing call rather
// than an empty page.
func TestCatalogListClosedStore(t *testing.T) {
	t.Parallel()

	db := newStore(t)
	lib := NewCatalog(db, testKey)
	require.NoError(t, db.Close())

	// tests lists each call, made against the closed store.
	tests := []struct {
		// call makes the call and returns its error.
		call func(ctx context.Context) error
		// name names the case.
		name string
	}{
		{
			name: "artists",
			call: func(ctx context.Context) error {
				_, err := lib.Artists(ctx, catalog.ArtistQuery{Offset: 0, Limit: 10})

				return err
			},
		},
		{
			name: "tracks",
			call: func(ctx context.Context) error {
				_, err := lib.Tracks(ctx, catalog.TrackQuery{Offset: 0, Limit: 10})

				return err
			},
		},
		{
			name: "count artists",
			call: func(ctx context.Context) error {
				_, err := lib.countArtists(ctx)

				return err
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.call(t.Context())
			require.Error(t, err)
			require.NotErrorIs(t, err, catalog.ErrBadListQuery)
		})
	}
}

// listRows returns the small test index with two more albums whose artists differ only in case.
// With them the listings show how they order names that tie when case is ignored. One of the two
// albums is filed under its track artist.
//
// Returns:
//   - []indexRow: the rows.
func listRows() []indexRow {
	return append(catalogRows(),
		indexRow{
			path: "/music/air/Moon Safari/01 La femme d'argent.flac", title: "La femme d'argent",
			artist: "air", album: "Moon Safari", mtime: 30, durationMS: 427_000, discNo: 1,
			trackNo: 1, year: 1998,
		},
		indexRow{
			path: "/music/AIR/Talkie Walkie/01 Venus.flac", title: "Venus", artist: "AIR",
			album: "Talkie Walkie", albumArtist: "AIR", mtime: 20, durationMS: 240_000, discNo: 1,
			trackNo: 1, year: 2004,
		},
	)
}

// TestCatalogTracksUsesIndex covers the track listing's order matching the tracks_listing index
// term for term, so SQLite reads the order of every track from the index alone rather than sorting
// every track. An order that drifts from the index would still list right, but the Tracks view
// would open slower on a large library.
func TestCatalogTracksUsesIndex(t *testing.T) {
	t.Parallel()

	c := listCatalog(t)

	rows, err := c.db.Read().QueryContext(t.Context(),
		`EXPLAIN QUERY PLAN SELECT t.id FROM tracks t ORDER BY `+store.TrackOrderBy(&catalog.TrackQuery{}))
	require.NoError(t, err)

	defer func() { require.NoError(t, rows.Close()) }()

	var plan []string

	for rows.Next() {
		var (
			id, parent, unused int
			detail             string
		)

		require.NoError(t, rows.Scan(&id, &parent, &unused, &detail))

		plan = append(plan, detail)
	}

	require.NoError(t, rows.Err())
	assert.Equal(t, []string{"SCAN t USING COVERING INDEX tracks_listing"}, plan)
}

// listCatalog returns a catalog over the small test index and two more albums whose artists
// differ only in case.
//
// Parameters:
//   - t: the test, which closes the store when it ends.
//
// Returns:
//   - *Catalog: the catalog.
func listCatalog(t *testing.T) *Catalog {
	t.Helper()

	db := newStore(t)
	insertRows(t, db, listRows())

	return NewCatalog(db, testKey)
}
