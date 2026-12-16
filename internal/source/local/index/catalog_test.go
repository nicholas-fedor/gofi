// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package index

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// TestCatalogAlbums covers paging through the local albums:
//   - the order by latest change, with ties broken by title.
//   - the listing's total on every page.
//   - short and empty pages at and past the end.
//   - one artist's albums, whether its tags name it as album artist or track artist.
func TestCatalogAlbums(t *testing.T) {
	t.Parallel()

	lib := fixtureCatalog(t)

	// tests lists each query, the titles of the page it should return and the listing's total.
	tests := []struct {
		// name names the case.
		name string
		// query is the page to request.
		query catalog.AlbumQuery
		// want lists the titles of the page, in order.
		want []string
		// total is the size of the whole listing.
		total int
	}{
		{
			name:  "whole listing",
			query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 100},
			want: []string{
				"Mezzanine", "Blue Lines", "Protection", "THE BOOK", "First Love", "Homogenic", "Demos",
			},
			total: 7,
		},
		{
			name:  "first page",
			query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 3},
			want:  []string{"Mezzanine", "Blue Lines", "Protection"},
			total: 7,
		},
		{
			name:  "middle page",
			query: catalog.AlbumQuery{Artist: "", Offset: 3, Limit: 3},
			want:  []string{"THE BOOK", "First Love", "Homogenic"},
			total: 7,
		},
		{
			name:  "short last page",
			query: catalog.AlbumQuery{Artist: "", Offset: 6, Limit: 3},
			want:  []string{"Demos"},
			total: 7,
		},
		{
			name:  "offset at the end",
			query: catalog.AlbumQuery{Artist: "", Offset: 7, Limit: 3},
			want:  nil,
			total: 7,
		},
		{
			name:  "offset past the end",
			query: catalog.AlbumQuery{Artist: "", Offset: 50, Limit: 3},
			want:  nil,
			total: 7,
		},
		{
			name:  "artist",
			query: catalog.AlbumQuery{Artist: "Massive Attack", Offset: 0, Limit: 100},
			want:  []string{"Mezzanine", "Blue Lines", "Protection"},
			total: 3,
		},
		{
			name:  "artist page",
			query: catalog.AlbumQuery{Artist: "Massive Attack", Offset: 1, Limit: 1},
			want:  []string{"Blue Lines"},
			total: 3,
		},
		{
			name:  "artist past the end",
			query: catalog.AlbumQuery{Artist: "Massive Attack", Offset: 5, Limit: 1},
			want:  nil,
			total: 3,
		},
		{
			name:  "artist named only by track artists",
			query: catalog.AlbumQuery{Artist: "Björk", Offset: 0, Limit: 10},
			want:  []string{"Homogenic"},
			total: 1,
		},
		{
			name:  "guest artist has no albums of its own",
			query: catalog.AlbumQuery{Artist: "Massive Attack feat. Elizabeth Fraser", Offset: 0, Limit: 10},
			want:  nil,
			total: 0,
		},
		{
			name:  "artist without albums",
			query: catalog.AlbumQuery{Artist: "Session Band", Offset: 0, Limit: 10},
			want:  nil,
			total: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			page, err := lib.Albums(t.Context(), tt.query)
			require.NoError(t, err)
			assert.Equal(t, tt.want, albumTitles(page.Items))
			assert.Equal(t, tt.total, page.Total)

			want := catalogAlbums()
			for _, album := range page.Items {
				assert.Equal(t, want[album.Title], album)
			}
		})
	}
}

// TestCatalogShelves covers browsing the index by genre and decade: the genres its albums carry in
// name order, the decades they come from newest first, and the albums of one genre or one decade
// in the listing's order, with the count of that listing.
func TestCatalogShelves(t *testing.T) {
	t.Parallel()

	lib := fixtureCatalog(t)
	ctx := t.Context()

	genres, err := lib.genres(ctx)
	require.NoError(t, err)
	assert.Equal(t, []string{"J-Pop", "Trip Hop"}, genres)

	decades, err := lib.decades(ctx)
	require.NoError(t, err)
	assert.Equal(t, []int{2020, 2010, 1990}, decades)

	page, err := lib.Albums(ctx, catalog.AlbumQuery{Genre: "Trip Hop", Limit: 10})
	require.NoError(t, err)
	assert.Equal(t, []string{"Mezzanine"}, albumTitles(page.Items))
	assert.Equal(t, 1, page.Total)

	page, err = lib.Albums(ctx, catalog.AlbumQuery{Decade: 1990, Limit: 10})
	require.NoError(t, err)
	assert.Equal(t, []string{"Blue Lines", "Protection", "First Love", "Homogenic"}, albumTitles(page.Items))
	assert.Equal(t, 4, page.Total)

	page, err = lib.Albums(ctx, catalog.AlbumQuery{Decade: 1990, Offset: 9, Limit: 10})
	require.NoError(t, err)
	assert.Equal(t, 4, page.Total, "a page past the end counts the decade's albums")
}

// TestCatalogAlbumOverlong covers an album whose tracks add up past the longest Duration, about
// 292 years, as two files whose headers claim such lengths do. Its length is the longest
// Duration rather than one that wraps.
func TestCatalogAlbumOverlong(t *testing.T) {
	t.Parallel()

	db := newStore(t)
	longest := time.Duration(math.MaxInt64).Milliseconds()
	insertRows(t, db, []indexRow{
		{path: "/music/Drone/Endless/01 One.flac", title: "One", artist: "Drone", album: "Endless", durationMS: longest},
		{path: "/music/Drone/Endless/02 Two.flac", title: "Two", artist: "Drone", album: "Endless", durationMS: longest},
	})

	page, err := NewCatalog(db, testKey).Albums(t.Context(), catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 10})
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	assert.Equal(t, time.Duration(math.MaxInt64), page.Items[0].Duration)
}

// TestCatalogAlbumsBadQuery covers refusing a page that no listing has, before any query runs.
func TestCatalogAlbumsBadQuery(t *testing.T) {
	t.Parallel()

	lib := fixtureCatalog(t)

	// tests lists each query that should be refused.
	tests := []struct {
		// name names the case.
		name string
		// query is the page to request.
		query catalog.AlbumQuery
	}{
		{name: "negative offset", query: catalog.AlbumQuery{Artist: "", Offset: -1, Limit: 10}},
		{name: "zero limit", query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 0}},
		{name: "negative limit", query: catalog.AlbumQuery{Artist: "Björk", Offset: 0, Limit: -1}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			page, err := lib.Albums(t.Context(), tt.query)
			require.ErrorIs(t, err, catalog.ErrBadAlbumQuery)
			assert.Empty(t, page.Items)
		})
	}
}

// TestCatalogAlbumTracks covers listing an album's tracks by disc, track number and path. It
// covers albums filed under an album artist, a track artist or no artist. It also covers refs
// that match no local album.
func TestCatalogAlbumTracks(t *testing.T) {
	t.Parallel()

	lib := fixtureCatalog(t)

	// tests lists each album ref and the refs of the tracks it should list.
	tests := []struct {
		// name names the case.
		name string
		// ref is the album ref to list.
		ref string
		// want lists the track refs, in order.
		want []string
	}{
		{
			name: "discs, then track numbers",
			ref:  "Massive Attack\x1fMezzanine",
			want: []string{
				"/music/Massive Attack/Mezzanine/1-01 Angel.flac",
				"/music/Massive Attack/Mezzanine/1-02 Black Milk.flac",
				"/music/Massive Attack/Mezzanine/1-03 Teardrop.flac",
				"/music/Massive Attack/Mezzanine/2-01 Angel (Mad Professor Remix).flac",
			},
		},
		{
			name: "filed under the track artist",
			ref:  "Massive Attack\x1fBlue Lines",
			want: []string{
				"/music/Massive Attack/Blue Lines/01 Safe from Harm.flac",
				"/music/Massive Attack/Blue Lines/02 One Love.flac",
			},
		},
		{
			name: "no artist, ordered by path",
			ref:  "\x1fDemos",
			want: []string{"/music/Demos/a.wav", "/music/Demos/b.wav"},
		},
		{name: "unknown album", ref: "Nobody\x1fNothing", want: nil},
		{name: "another artist's title", ref: "YOASOBI\x1fMezzanine", want: nil},
		{name: "guest artist", ref: "Massive Attack feat. Elizabeth Fraser\x1fMezzanine", want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tracks, err := lib.AlbumTracks(t.Context(), tt.ref)
			require.NoError(t, err)
			assert.Equal(t, tt.want, trackRefs(tracks))
		})
	}
}

// TestCatalogAlbumTracksFields covers the tags a listed track has:
//   - the catalog's key.
//   - the file path as the ref.
//   - the track's own artist rather than the album artist it is filed under.
//   - the album artist it is filed under as its artist ref, as the Artists view lists it.
//   - the ref of the album it is filed under.
//   - its genre, disc and track number.
//   - the format its header declares.
func TestCatalogAlbumTracksFields(t *testing.T) {
	t.Parallel()

	tracks, err := fixtureCatalog(t).AlbumTracks(t.Context(), "Massive Attack\x1fMezzanine")
	require.NoError(t, err)
	require.Len(t, tracks, 4)
	assert.Equal(t, catalog.Track{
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
	}, tracks[1])
}

// TestCatalogAlbumTracksBadRef covers refusing refs that no listing returns: one without the
// separator and ones without a title.
func TestCatalogAlbumTracksBadRef(t *testing.T) {
	t.Parallel()

	lib := fixtureCatalog(t)

	// tests lists each malformed ref.
	tests := []struct {
		// name names the case.
		name string
		// ref is the album ref to list.
		ref string
	}{
		{name: "no separator", ref: "Mezzanine"},
		{name: "empty", ref: ""},
		{name: "no title", ref: "Massive Attack\x1f"},
		{name: "separator only", ref: "\x1f"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tracks, err := lib.AlbumTracks(t.Context(), tt.ref)
			require.ErrorIs(t, err, errBadAlbumRef)
			assert.Empty(t, tracks)
		})
	}
}

// TestCatalogClosedStore covers reporting a query failure from every catalog call rather than
// an empty result.
func TestCatalogClosedStore(t *testing.T) {
	t.Parallel()

	db := newStore(t)
	lib := NewCatalog(db, testKey)
	require.NoError(t, db.Close())

	// tests lists each call, made against the closed store.
	tests := []struct {
		// name names the case.
		name string
		// call makes the call and returns its error.
		call func(ctx context.Context) error
	}{
		{
			name: "albums",
			call: func(ctx context.Context) error {
				_, err := lib.Albums(ctx, catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 10})

				return err
			},
		},
		{
			name: "album tracks",
			call: func(ctx context.Context) error {
				_, err := lib.AlbumTracks(ctx, "Massive Attack\x1fMezzanine")

				return err
			},
		},
		{
			name: "search",
			call: func(ctx context.Context) error {
				_, err := lib.Search(ctx, "mass", catalog.KindAll, 10)

				return err
			},
		},
		{
			name: "search CJK",
			call: func(ctx context.Context) error {
				_, err := lib.Search(ctx, "夜に", catalog.KindAll, 10)

				return err
			},
		},
		{
			name: "genres",
			call: func(ctx context.Context) error {
				_, err := lib.genres(ctx)

				return err
			},
		},
		{
			name: "decades",
			call: func(ctx context.Context) error {
				_, err := lib.decades(ctx)

				return err
			},
		},
		{
			name: "count albums",
			call: func(ctx context.Context) error {
				filter, args := albumFilter(&catalog.AlbumQuery{Artist: "Björk"})
				_, err := lib.countAlbums(ctx, filter, args)

				return err
			},
		},
		{
			name: "search albums",
			call: func(ctx context.Context) error {
				find := ftsFinder([]string{"mass"}, 10)
				_, err := lib.searchAlbums(ctx, &find)

				return err
			},
		},
		{
			name: "search tracks",
			call: func(ctx context.Context) error {
				find := likeFinder([]string{"夜に"}, 10)
				_, err := lib.searchTracks(ctx, &find)

				return err
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.call(t.Context())
			require.Error(t, err)
			require.NotErrorIs(t, err, catalog.ErrBadAlbumQuery)
			require.NotErrorIs(t, err, errBadAlbumRef)
		})
	}
}

// TestAlbumSorts covers the orders the local catalog offers, in menu order, and each call
// returning its own slice.
func TestAlbumSorts(t *testing.T) {
	t.Parallel()

	sorts := store.AlbumOrders()
	assert.Equal(t, []catalog.AlbumSort{
		catalog.SortAdded, catalog.SortName, catalog.SortArtist, catalog.SortYear, catalog.SortGenre,
		catalog.SortTracks, catalog.SortLength,
	}, sorts)

	sorts[0] = catalog.SortRandom
	assert.Equal(t, catalog.SortAdded, store.AlbumOrders()[0])
}

// TestCatalogAlbumsSorted covers each order the catalog supports over the whole listing, one
// artist's albums and a page cut from the middle. Names ignore ASCII case and a leading article,
// which sorts THE BOOK under B. The album without an artist files last by artist. A year is an album's latest,
// which puts Mezzanine at 2019 for its bonus disc. Demos, without a year, comes last.
func TestCatalogAlbumsSorted(t *testing.T) {
	t.Parallel()

	lib := fixtureCatalog(t)

	// tests lists each query, the titles of the page it should return and the listing's total.
	tests := []struct {
		// name names the case.
		name string
		// query is the page to request.
		query catalog.AlbumQuery
		// want lists the titles of the page, in order.
		want []string
		// total is the size of the whole listing.
		total int
	}{
		{
			name:  "added",
			query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 100, Sort: catalog.SortAdded},
			want: []string{
				"Mezzanine", "Blue Lines", "Protection", "THE BOOK", "First Love", "Homogenic", "Demos",
			},
			total: 7,
		},
		{
			name:  "name",
			query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 100, Sort: catalog.SortName},
			want: []string{
				"Blue Lines", "THE BOOK", "Demos", "First Love", "Homogenic", "Mezzanine", "Protection",
			},
			total: 7,
		},
		{
			name:  "artist",
			query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 100, Sort: catalog.SortArtist},
			want: []string{
				"Homogenic", "Blue Lines", "Mezzanine", "Protection", "THE BOOK", "First Love", "Demos",
			},
			total: 7,
		},
		{
			name:  "year",
			query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 100, Sort: catalog.SortYear},
			want: []string{
				"Blue Lines", "Protection", "Homogenic", "First Love", "Mezzanine", "THE BOOK", "Demos",
			},
			total: 7,
		},
		{
			name:  "added reversed",
			query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 100, Sort: catalog.SortAdded, Reversed: true},
			want: []string{
				"Demos", "Homogenic", "First Love", "THE BOOK", "Blue Lines", "Protection", "Mezzanine",
			},
			total: 7,
		},
		{
			name:  "name reversed, without a title still last",
			query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 100, Sort: catalog.SortName, Reversed: true},
			want: []string{
				"Protection", "Mezzanine", "Homogenic", "First Love", "Demos", "THE BOOK", "Blue Lines",
			},
			total: 7,
		},
		{
			name:  "artist reversed, without an artist still last",
			query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 100, Sort: catalog.SortArtist, Reversed: true},
			want: []string{
				"First Love", "THE BOOK", "Blue Lines", "Mezzanine", "Protection", "Homogenic", "Demos",
			},
			total: 7,
		},
		{
			name:  "year reversed, without a year still last",
			query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 100, Sort: catalog.SortYear, Reversed: true},
			want: []string{
				"THE BOOK", "Mezzanine", "First Love", "Homogenic", "Protection", "Blue Lines", "Demos",
			},
			total: 7,
		},
		{
			name:  "genre, without a genre last by artist",
			query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 100, Sort: catalog.SortGenre},
			want: []string{
				"THE BOOK", "Mezzanine", "Homogenic", "Blue Lines", "Protection", "First Love", "Demos",
			},
			total: 7,
		},
		{
			name:  "genre reversed, without a genre still last",
			query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 100, Sort: catalog.SortGenre, Reversed: true},
			want: []string{
				"Mezzanine", "THE BOOK", "Homogenic", "Blue Lines", "Protection", "First Love", "Demos",
			},
			total: 7,
		},
		{
			name:  "tracks, the most first",
			query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 100, Sort: catalog.SortTracks},
			want: []string{
				"Mezzanine", "Blue Lines", "Demos", "Homogenic", "Protection", "THE BOOK", "First Love",
			},
			total: 7,
		},
		{
			name:  "tracks reversed, the fewest first",
			query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 100, Sort: catalog.SortTracks, Reversed: true},
			want: []string{
				"Homogenic", "Protection", "THE BOOK", "First Love", "Blue Lines", "Demos", "Mezzanine",
			},
			total: 7,
		},
		{
			name:  "length, the longest first",
			query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 100, Sort: catalog.SortLength},
			want: []string{
				"Mezzanine", "Blue Lines", "Protection", "First Love", "Homogenic", "THE BOOK", "Demos",
			},
			total: 7,
		},
		{
			name:  "length reversed, the shortest first",
			query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 100, Sort: catalog.SortLength, Reversed: true},
			want: []string{
				"Demos", "THE BOOK", "Homogenic", "First Love", "Protection", "Blue Lines", "Mezzanine",
			},
			total: 7,
		},
		{
			name:  "name page",
			query: catalog.AlbumQuery{Artist: "", Offset: 2, Limit: 3, Sort: catalog.SortName},
			want:  []string{"Demos", "First Love", "Homogenic"},
			total: 7,
		},
		{
			name:  "year past the end",
			query: catalog.AlbumQuery{Artist: "", Offset: 7, Limit: 3, Sort: catalog.SortYear},
			want:  nil,
			total: 7,
		},
		{
			name:  "artist added",
			query: catalog.AlbumQuery{Artist: "Massive Attack", Offset: 0, Limit: 10, Sort: catalog.SortAdded},
			want:  []string{"Mezzanine", "Blue Lines", "Protection"},
			total: 3,
		},
		{
			name:  "artist name",
			query: catalog.AlbumQuery{Artist: "Massive Attack", Offset: 0, Limit: 10, Sort: catalog.SortName},
			want:  []string{"Blue Lines", "Mezzanine", "Protection"},
			total: 3,
		},
		{
			name:  "artist artist",
			query: catalog.AlbumQuery{Artist: "Massive Attack", Offset: 0, Limit: 10, Sort: catalog.SortArtist},
			want:  []string{"Blue Lines", "Mezzanine", "Protection"},
			total: 3,
		},
		{
			name:  "artist year",
			query: catalog.AlbumQuery{Artist: "Massive Attack", Offset: 0, Limit: 10, Sort: catalog.SortYear},
			want:  []string{"Blue Lines", "Protection", "Mezzanine"},
			total: 3,
		},
		{
			name:  "artist year page",
			query: catalog.AlbumQuery{Artist: "Massive Attack", Offset: 1, Limit: 1, Sort: catalog.SortYear},
			want:  []string{"Protection"},
			total: 3,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			page, err := lib.Albums(t.Context(), tt.query)
			require.NoError(t, err)
			assert.Equal(t, tt.want, albumTitles(page.Items))
			assert.Equal(t, tt.total, page.Total)

			want := catalogAlbums()
			for _, album := range page.Items {
				assert.Equal(t, want[album.Title], album)
			}
		})
	}
}

// TestCatalogAlbumsUnsupportedSort covers refusing the orders the index cannot list in: play
// counts and a random order. It also covers a value that is not an order. Each is refused with
// or without an artist.
func TestCatalogAlbumsUnsupportedSort(t *testing.T) {
	t.Parallel()

	lib := fixtureCatalog(t)

	for _, sort := range []catalog.AlbumSort{catalog.SortPlays, catalog.SortRandom, catalog.AlbumSort(99)} {
		for _, artist := range []string{"", "Massive Attack"} {
			t.Run(sort.String()+"/"+artist, func(t *testing.T) {
				t.Parallel()

				page, err := lib.Albums(t.Context(), catalog.AlbumQuery{
					Artist: artist, Offset: 0, Limit: 10, Sort: sort,
				})
				require.ErrorIs(t, err, catalog.ErrUnsupportedSort)
				assert.Empty(t, page.Items)
			})
		}
	}
}
