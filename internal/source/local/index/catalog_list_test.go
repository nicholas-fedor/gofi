// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package index

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// listOrder lists the paths of the listing tests' index in the order of the track listing, by
// each track's own artist. So Black Milk, whose artist is Massive Attack feat. Elizabeth
// Fraser, follows every track of Massive Attack. It does not sit in Mezzanine, the album it is
// filed under. The tracks without an artist come last.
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
		// query is the page to ask for.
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

			page, err := lib.Artists(t.Context(), tt.query)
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

// TestCatalogArtistsSelectAlbums covers every listed artist's ref selecting its albums through
// [Catalog.Albums], as many as the artist's album count.
func TestCatalogArtistsSelectAlbums(t *testing.T) {
	t.Parallel()

	lib := listCatalog(t)

	page, err := lib.Artists(t.Context(), catalog.ListQuery{Offset: 0, Limit: 100})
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
// Tracks without an album or an artist are listed.
func TestCatalogTracks(t *testing.T) {
	t.Parallel()

	lib := listCatalog(t)

	// tests lists each query and the paths of the page it should return.
	tests := []struct {
		// name names the case.
		name string
		// want lists the refs of the page, in order.
		want []string
		// query is the page to ask for.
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

			page, err := lib.Tracks(t.Context(), tt.query)
			require.NoError(t, err)
			assert.Equal(t, tt.want, trackRefs(page.Items))
			assert.Equal(t, len(listOrder), page.Total)
		})
	}
}

// TestCatalogTracksFields covers the tags a listed track carries:
//   - the catalog's key.
//   - the file path as the ref.
//   - the track's own artist rather than the album artist it is filed under.
//   - the album artist it is filed under as its artist ref, as the Artists view lists it.
//   - the ref of the album it is filed under.
//   - its genre, disc and track number.
//   - the format its header declares.
func TestCatalogTracksFields(t *testing.T) {
	t.Parallel()

	page, err := listCatalog(t).Tracks(t.Context(), catalog.ListQuery{Offset: 9, Limit: 1})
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

		artists, err := lib.Artists(t.Context(), query)
		require.NoError(t, err)
		assert.Equal(t, catalog.Page[catalog.Artist]{Items: nil, Total: 0}, artists, "artists at %d", offset)

		tracks, err := lib.Tracks(t.Context(), query)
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
		// query is the page to ask for.
		query catalog.ListQuery
	}{
		{name: "negative offset", query: catalog.ListQuery{Offset: -1, Limit: 10}},
		{name: "zero limit", query: catalog.ListQuery{Offset: 0, Limit: 0}},
		{name: "negative limit", query: catalog.ListQuery{Offset: 5, Limit: -1}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			artists, err := lib.Artists(t.Context(), tt.query)
			require.ErrorIs(t, err, catalog.ErrBadListQuery)
			assert.Empty(t, artists.Items)

			tracks, err := lib.Tracks(t.Context(), tt.query)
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
				_, err := lib.Artists(ctx, catalog.ListQuery{Offset: 0, Limit: 10})

				return err
			},
		},
		{
			name: "tracks",
			call: func(ctx context.Context) error {
				_, err := lib.Tracks(ctx, catalog.ListQuery{Offset: 0, Limit: 10})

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
		{
			name: "count tracks",
			call: func(ctx context.Context) error {
				_, err := lib.countTracks(ctx)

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

// listRows returns the small test index with two more albums whose artists differ only in case,
// so the listings show how they order names that tie when case is ignored. One of them is filed
// under its track artist.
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
// term for term, so SQLite serves each page from the index rather than sorting every track. An
// order that drifts from the index would still list right, but slowly on a large library.
func TestCatalogTracksUsesIndex(t *testing.T) {
	t.Parallel()

	c := listCatalog(t)

	rows, err := c.db.Read().QueryContext(t.Context(),
		`EXPLAIN QUERY PLAN SELECT `+trackColumns+` FROM tracks t ORDER BY `+trackOrder+` LIMIT 5 OFFSET 0`)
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
	assert.Equal(t, []string{"SCAN t USING INDEX tracks_listing"}, plan)
}

// listCatalog returns a catalog over the small test index and two more albums whose artists
// differ only in case.
//
// Parameters:
//   - t: the test, which owns the store.
//
// Returns:
//   - *Catalog: the catalog.
func listCatalog(t *testing.T) *Catalog {
	t.Helper()

	db := newStore(t)
	insertRows(t, db, listRows())

	return NewCatalog(db, testKey)
}
