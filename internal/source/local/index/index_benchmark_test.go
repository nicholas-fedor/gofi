// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package index

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// benchTracks is how many local tracks the benchmark index holds, in 2,000 albums of 10 tracks by
// 200 artists.
const benchTracks = 20_000

// benchRows returns n local tracks in albums of 10, with 10 albums to an artist, each album changed
// after the one before it.
//
// Parameters:
//   - n: how many tracks to return.
//
// Returns:
//   - []indexRow: the rows.
func benchRows(n int) []indexRow {
	rows := make([]indexRow, 0, n)

	for i := range n {
		albumNo, trackNo := i/10, i%10+1
		artist := fmt.Sprintf("Artist %03d", albumNo/10)
		album := fmt.Sprintf("Album %04d", albumNo)

		rows = append(rows, indexRow{
			path:  fmt.Sprintf("/music/%s/%s/%02d Track %d.flac", artist, album, trackNo, trackNo),
			title: fmt.Sprintf("Track %d", trackNo), artist: artist, album: album, albumArtist: artist,
			genre: "Rock", mtime: int64(i), durationMS: 200_000, discNo: 1, trackNo: trackNo,
			year: 1980 + albumNo%40,
		})
	}

	return rows
}

// newBenchCatalog returns a catalog over an index of 20,000 local tracks.
//
// Parameters:
//   - b: the benchmark, which closes the store when it ends.
//
// Returns:
//   - *Catalog: the catalog.
func newBenchCatalog(b *testing.B) *Catalog {
	b.Helper()

	db := newStore(b)
	insertRows(b, db, benchRows(benchTracks))

	return NewCatalog(db, testKey)
}

// BenchmarkCatalogAlbums measures loading one page of albums from an index of 20,000 local tracks.
//
// The TUI does so for each page it shows. The first page, the last page, and the page past the end
// come from the kept listing of every album. An artist's albums are read from the albums table.
func BenchmarkCatalogAlbums(b *testing.B) {
	lib := newBenchCatalog(b)

	// benchmarks lists each page to load.
	benchmarks := []struct {
		// name names the case.
		name string
		// query is the page.
		query catalog.AlbumQuery
	}{
		{name: "first page", query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 100}},
		{name: "last page", query: catalog.AlbumQuery{Artist: "", Offset: 1_900, Limit: 100}},
		{name: "past the end", query: catalog.AlbumQuery{Artist: "", Offset: 2_000, Limit: 100}},
		{name: "artist", query: catalog.AlbumQuery{Artist: "Artist 042", Offset: 0, Limit: 100}},
	}

	for _, bm := range benchmarks {
		b.Run(bm.name, func(b *testing.B) {
			for b.Loop() {
				page, err := lib.Albums(b.Context(), bm.query)
				require.NoError(b, err)
				require.Positive(b, page.Total)
			}
		})
	}
}

// BenchmarkCatalogSearch measures one search over an index of 20,000 local tracks.
//
// The TUI runs one as the user types. It searches for a word that matches every track and for one
// that matches a few. It also searches for CJK text that matches none through a scan of every row.
func BenchmarkCatalogSearch(b *testing.B) {
	lib := newBenchCatalog(b)

	// benchmarks lists each query to search for.
	benchmarks := []struct {
		// name names the case.
		name string
		// query is the search text.
		query string
	}{
		{name: "every track", query: "rock"},
		{name: "one album", query: "album 0042"},
		{name: "CJK", query: "夜に"},
	}

	for _, bm := range benchmarks {
		b.Run(bm.name, func(b *testing.B) {
			for b.Loop() {
				_, err := lib.Search(b.Context(), bm.query, catalog.KindAll, 10)
				require.NoError(b, err)
			}
		})
	}
}

// BenchmarkCatalogArtists measures loading one page of artists from an index of 20,000 local
// tracks, which the TUI does for each page of its Artists view, grouping every track each time.
func BenchmarkCatalogArtists(b *testing.B) {
	lib := newBenchCatalog(b)

	// benchmarks lists each page to load.
	benchmarks := []struct {
		// name names the case.
		name string
		// query is the page.
		query catalog.ListQuery
	}{
		{name: "first page", query: catalog.ListQuery{Offset: 0, Limit: 100}},
		{name: "last page", query: catalog.ListQuery{Offset: 100, Limit: 100}},
		{name: "past the end", query: catalog.ListQuery{Offset: 200, Limit: 100}},
	}

	for _, bm := range benchmarks {
		b.Run(bm.name, func(b *testing.B) {
			for b.Loop() {
				page, err := lib.Artists(b.Context(), catalog.ArtistQuery{Offset: bm.query.Offset, Limit: bm.query.Limit})
				require.NoError(b, err)
				require.Positive(b, page.Total)
			}
		})
	}
}

// BenchmarkCatalogTracks measures loading one page of tracks from an index of 20,000 local tracks,
// which the TUI does for each page of its Tracks view. Each page reads its tracks by id from the
// kept order of the listing.
func BenchmarkCatalogTracks(b *testing.B) {
	lib := newBenchCatalog(b)

	// benchmarks lists each page to load.
	benchmarks := []struct {
		// name names the case.
		name string
		// query is the page.
		query catalog.ListQuery
	}{
		{name: "first page", query: catalog.ListQuery{Offset: 0, Limit: 100}},
		{name: "last page", query: catalog.ListQuery{Offset: benchTracks - 100, Limit: 100}},
		{name: "past the end", query: catalog.ListQuery{Offset: benchTracks, Limit: 100}},
	}

	for _, bm := range benchmarks {
		b.Run(bm.name, func(b *testing.B) {
			for b.Loop() {
				page, err := lib.Tracks(b.Context(), catalog.TrackQuery{Offset: bm.query.Offset, Limit: bm.query.Limit})
				require.NoError(b, err)
				require.Equal(b, benchTracks, page.Total)
			}
		})
	}
}

// BenchmarkTracksDeepPage measures one page of 100 tracks from the middle of the 20,000-track
// listing, by artist, which the tracks table has an index for, and by title, which it has none for.
// Both read the page by id from the kept order.
func BenchmarkTracksDeepPage(b *testing.B) {
	for _, sort := range []catalog.TrackSort{catalog.TrackArtist, catalog.TrackTitle} {
		b.Run(sort.String(), func(b *testing.B) {
			c := newBenchCatalog(b)
			query := catalog.TrackQuery{Offset: benchTracks / 2, Limit: 100, Sort: sort, Reversed: false}

			b.ReportAllocs()

			for b.Loop() {
				_, err := c.Tracks(b.Context(), query)
				require.NoError(b, err)
			}
		})
	}
}
