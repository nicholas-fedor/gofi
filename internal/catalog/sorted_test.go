// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import (
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// artistDiscography returns an artist's albums as a server might send them whole, in an order
// of its own: by ID. Their dates, years, names and play counts each give a different order, and
// two albums tie on everything but their ID.
//
// Returns:
//   - []PlayedAlbum: the albums.
func artistDiscography() []PlayedAlbum {
	day := func(n int) time.Time { return time.Date(2024, time.May, n, 10, 0, 0, 0, time.UTC) }

	return []PlayedAlbum{
		{Album: Album{Ref: "a1", Title: "Mezzanine", Artist: "Massive Attack", Added: day(3), Year: 1998}, Plays: 9},
		{Album: Album{Ref: "a2", Title: "blue Lines", Artist: "Massive Attack", Added: day(1), Year: 1991}, Plays: 0},
		{Album: Album{Ref: "a3", Title: "Heligoland", Artist: "Massive Attack", Added: day(5), Year: 2010}, Plays: 3},
		{Album: Album{Ref: "a4", Title: "Collected", Artist: "massive attack", Added: day(4), Year: 0}, Plays: 3},
		{Album: Album{Ref: "a5", Title: "Collected", Artist: "massive attack", Added: day(4), Year: 0}, Plays: 3},
	}
}

// TestAlbumSorts covers the orders every server kind offers, in menu order, and each call
// returning its own slice.
func TestAlbumSorts(t *testing.T) {
	t.Parallel()

	sorts := AlbumSorts()
	assert.Equal(t, []AlbumSort{
		SortAdded, SortName, SortArtist, SortYear, SortPlays,
		SortRandom,
	}, sorts)

	sorts[0] = SortRandom
	assert.Equal(t, SortAdded, AlbumSorts()[0])
}

// TestSortedPage covers the orders gofi applies to a listing a server sends whole:
//   - newest first.
//   - by name ignoring case.
//   - by artist and then name.
//   - by year oldest first, with albums without a year last.
//   - by play count most first.
//   - each of those the other way, with albums without a year still last.
//
// Albums that tie on everything else keep the order of their refs, so pages cut from the
// listing are the same from one call to the next. Each page counts the whole listing.
func TestSortedPage(t *testing.T) {
	t.Parallel()

	// tests lists each order and page and the refs it should have.
	tests := []struct {
		// name names the case.
		name string
		// want are the refs on the page.
		want []string
		// query is the page.
		query AlbumQuery
	}{
		{
			name:  "added",
			query: AlbumQuery{Artist: "ar1", Offset: 0, Limit: 10, Sort: SortAdded},
			want:  []string{"a3", "a4", "a5", "a1", "a2"},
		},
		{
			name:  "name",
			query: AlbumQuery{Artist: "ar1", Offset: 0, Limit: 10, Sort: SortName},
			want:  []string{"a2", "a4", "a5", "a3", "a1"},
		},
		{
			name:  "artist",
			query: AlbumQuery{Artist: "ar1", Offset: 0, Limit: 10, Sort: SortArtist},
			want:  []string{"a2", "a3", "a1", "a4", "a5"},
		},
		{
			name:  "year",
			query: AlbumQuery{Artist: "ar1", Offset: 0, Limit: 10, Sort: SortYear},
			want:  []string{"a2", "a1", "a3", "a4", "a5"},
		},
		{
			name:  "plays",
			query: AlbumQuery{Artist: "ar1", Offset: 0, Limit: 10, Sort: SortPlays},
			want:  []string{"a1", "a4", "a5", "a3", "a2"},
		},
		{
			name:  "page",
			query: AlbumQuery{Artist: "ar1", Offset: 1, Limit: 2, Sort: SortYear},
			want:  []string{"a1", "a3"},
		},
		{
			name:  "added reversed",
			query: AlbumQuery{Artist: "ar1", Offset: 0, Limit: 10, Sort: SortAdded, Reversed: true},
			want:  []string{"a2", "a1", "a4", "a5", "a3"},
		},
		{
			name:  "name reversed",
			query: AlbumQuery{Artist: "ar1", Offset: 0, Limit: 10, Sort: SortName, Reversed: true},
			want:  []string{"a1", "a3", "a4", "a5", "a2"},
		},
		{
			name:  "artist reversed",
			query: AlbumQuery{Artist: "ar1", Offset: 0, Limit: 10, Sort: SortArtist, Reversed: true},
			want:  []string{"a4", "a5", "a2", "a3", "a1"},
		},
		{
			name:  "year reversed, still without a year last",
			query: AlbumQuery{Artist: "ar1", Offset: 0, Limit: 10, Sort: SortYear, Reversed: true},
			want:  []string{"a3", "a1", "a2", "a4", "a5"},
		},
		{
			name:  "plays reversed",
			query: AlbumQuery{Artist: "ar1", Offset: 0, Limit: 10, Sort: SortPlays, Reversed: true},
			want:  []string{"a2", "a4", "a5", "a3", "a1"},
		},
		{
			name:  "past the end",
			query: AlbumQuery{Artist: "ar1", Offset: 5, Limit: 2, Sort: SortName},
			want:  []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			page, err := SortedPage(artistDiscography(), tt.query)
			require.NoError(t, err)
			assert.Equal(t, tt.want, refs(page.Items))
			assert.Equal(t, 5, page.Total)
		})
	}
}

// TestSortedPageByDetail covers the orders gofi applies by what an album contains, to a listing a
// server sends whole:
//   - by genre from A to Z, each genre's albums by artist, the albums without a genre last.
//   - the most tracks first.
//   - the longest first, the albums of no known length last.
//   - each of those the other way, with the albums missing the value still last.
func TestSortedPageByDetail(t *testing.T) {
	t.Parallel()

	albums := func() []PlayedAlbum {
		return []PlayedAlbum{
			{Album: Album{
				Ref: "a1", Title: "Mezzanine", Artist: "Massive Attack", Genre: "Trip Hop", Tracks: 11,
				Duration: 63 * time.Minute,
			}},
			{Album: Album{
				Ref: "a2", Title: "Dummy", Artist: "Portishead", Genre: "trip hop", Tracks: 11,
				Duration: 49 * time.Minute,
			}},
			{Album: Album{
				Ref: "a3", Title: "Blue Train", Artist: "John Coltrane", Genre: "Jazz", Tracks: 5,
				Duration: 42 * time.Minute,
			}},
			{Album: Album{Ref: "a4", Title: "Bootleg", Artist: "Unknown", Genre: "", Tracks: 2, Duration: 0}},
		}
	}

	// tests lists each order and the refs it lists, in order.
	tests := []struct {
		// name names the case.
		name string
		// want are the refs, in order.
		want []string
		// sort is the order.
		sort AlbumSort
		// reversed runs the order the other way.
		reversed bool
	}{
		{name: "genre", sort: SortGenre, want: []string{"a3", "a1", "a2", "a4"}},
		{name: "genre reversed", sort: SortGenre, reversed: true, want: []string{"a2", "a1", "a3", "a4"}},
		{name: "tracks", sort: SortTracks, want: []string{"a2", "a1", "a3", "a4"}},
		{name: "tracks reversed", sort: SortTracks, reversed: true, want: []string{"a4", "a3", "a2", "a1"}},
		{name: "length", sort: SortLength, want: []string{"a1", "a2", "a3", "a4"}},
		{name: "length reversed", sort: SortLength, reversed: true, want: []string{"a3", "a2", "a1", "a4"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			page, err := SortedPage(albums(), AlbumQuery{Offset: 0, Limit: 10, Sort: tt.sort, Reversed: tt.reversed})
			require.NoError(t, err)
			assert.Equal(t, tt.want, refs(page.Items))
		})
	}
}

// TestSortedPageByKey covers the name orders gofi applies itself, which compare the key each
// name sorts under. A name sorts under the sort title its server sends, and a name without one sorts without a
// leading article. The Beatles then sorts under B, and an album titled The Wall with the sort
// title Wall comes after Abbey Road.
func TestSortedPageByKey(t *testing.T) {
	t.Parallel()

	album := func(title, sortTitle, artist string) PlayedAlbum {
		return PlayedAlbum{Album: Album{Ref: title, Title: title, SortTitle: sortTitle, Artist: artist}, Plays: 0}
	}

	list := []PlayedAlbum{
		album("The Wall", "Wall", "Pink Floyd"),
		album("Abbey Road", "", "The Beatles"),
		album("A Night at the Opera", "", "Queen"),
		album("Blue", "", "Joni Mitchell"),
	}

	byName, err := SortedPage(list, AlbumQuery{Offset: 0, Limit: 10, Sort: SortName})
	require.NoError(t, err)
	assert.Equal(t, []string{"Abbey Road", "Blue", "A Night at the Opera", "The Wall"}, refsOf(byName.Items))

	byArtist, err := SortedPage(list, AlbumQuery{Offset: 0, Limit: 10, Sort: SortArtist})
	require.NoError(t, err)
	assert.Equal(t, []string{"Abbey Road", "Blue", "The Wall", "A Night at the Opera"}, refsOf(byArtist.Items))
}

// refsOf returns the refs of albums, in order.
//
// Parameters:
//   - albums: the albums.
//
// Returns:
//   - []string: the refs.
func refsOf(albums []Album) []string {
	refs := make([]string, 0, len(albums))
	for i := range albums {
		refs = append(refs, albums[i].Ref)
	}

	return refs
}

// TestSortedPageRandom covers a random order of a whole listing. It is one sample of up to the
// limit, with each album at most once, and it counts only itself.
func TestSortedPageRandom(t *testing.T) {
	t.Parallel()

	every := []string{"a1", "a2", "a3", "a4", "a5"}

	page, err := SortedPage(artistDiscography(), AlbumQuery{
		Artist: "ar1", Offset: 0, Limit: 3, Sort: SortRandom,
	})
	require.NoError(t, err)
	require.Len(t, page.Items, 3)
	assert.Equal(t, 3, page.Total)
	assert.Subset(t, every, refs(page.Items))
	assert.Len(t, slices.Compact(slices.Sorted(slices.Values(refs(page.Items)))), len(page.Items), "no album twice")

	whole, err := SortedPage(artistDiscography(), AlbumQuery{
		Artist: "ar1", Offset: 0, Limit: 50, Sort: SortRandom,
	})
	require.NoError(t, err)
	assert.ElementsMatch(t, every, refs(whole.Items))
	assert.Equal(t, 5, whole.Total)
}

// TestSortedPageUnknownSort covers refusing a value that is no order.
func TestSortedPageUnknownSort(t *testing.T) {
	t.Parallel()

	page, err := SortedPage(artistDiscography(), AlbumQuery{
		Artist: "ar1", Offset: 0, Limit: 3, Sort: AlbumSort(99),
	})
	require.ErrorIs(t, err, ErrUnsupportedSort)
	assert.Empty(t, page.Items)

	_, err = albumCompare(AlbumQuery{Artist: "", Genre: "", Decade: 0, Offset: 0, Limit: 1, Sort: SortRandom, Reversed: false})
	require.ErrorIs(t, err, ErrUnsupportedSort, "the random order shuffles rather than compares")
}

// TestPastSample covers which pages lie past the one sample of a random listing, and the empty
// page with an unknown total that answers them.
func TestPastSample(t *testing.T) {
	t.Parallel()

	assert.False(t, PastSample(AlbumQuery{Artist: "", Offset: 0, Limit: 5, Sort: SortRandom}))
	assert.True(t, PastSample(AlbumQuery{Artist: "", Offset: 1, Limit: 5, Sort: SortRandom}))
	assert.True(t, PastSample(AlbumQuery{Artist: "ar1", Offset: 50, Limit: 5, Sort: SortRandom}))
	assert.False(t, PastSample(AlbumQuery{Artist: "", Offset: 50, Limit: 5, Sort: SortAdded}))

	page := AfterSample()
	assert.Empty(t, page.Items)
	assert.Equal(t, TotalUnknown, page.Total)
}

// TestCompareNames covers names comparing ignoring case first and exactly when they differ
// only in case. Every pair of names then has one order.
func TestCompareNames(t *testing.T) {
	t.Parallel()

	assert.Negative(t, compareNames("blue Lines", "Heligoland"))
	assert.Positive(t, compareNames("Mezzanine", "heligoland"))
	assert.Negative(t, compareNames("Dummy", "dummy"))
	assert.Zero(t, compareNames("Dummy", "Dummy"))
}

// refs returns the refs of albums, in order.
//
// Parameters:
//   - albums: the albums.
//
// Returns:
//   - []string: the refs, empty when there are no albums.
func refs(albums []Album) []string {
	out := make([]string, 0, len(albums))

	for i := range albums {
		out = append(out, albums[i].Ref)
	}

	return out
}

// sourcePlaylists returns a source's playlists as it might send them whole, in an order of its
// own. Their dates, names and counts each give a different order, and two playlists tie on
// everything but their ref.
//
// Returns:
//   - []DatedPlaylist: the playlists.
func sourcePlaylists() []DatedPlaylist {
	day := func(n int) time.Time { return time.Date(2026, time.March, n, 10, 0, 0, 0, time.UTC) }

	return []DatedPlaylist{
		{Playlist: Playlist{Ref: "p1", Title: "Road Trip", Count: 88}, Created: day(2), Changed: day(9)},
		{Playlist: Playlist{Ref: "p2", Title: "bristol Sound", Count: 31}, Created: day(4), Changed: day(5)},
		{Playlist: Playlist{Ref: "p3", Title: "Late Night", Count: 27}, Created: day(6), Changed: day(7)},
		{Playlist: Playlist{Ref: "p5", Title: "Ambient", Count: 12}, Created: day(1), Changed: day(1)},
		{Playlist: Playlist{Ref: "p4", Title: "Ambient", Count: 12}, Created: day(1), Changed: day(1)},
	}
}

// TestSortPlaylists covers the playlist orders gofi applies to a listing a source sends whole:
//   - the source's own order, kept as sent.
//   - newest first.
//   - by name ignoring case.
//   - latest change first.
//   - most tracks first.
//
// Playlists that tie fall to their names and then their refs, so pages cut from the listing are
// the same from one call to the next.
func TestSortPlaylists(t *testing.T) {
	t.Parallel()

	// tests lists each order and the refs it should list.
	tests := []struct {
		// name names the case.
		name string
		// want are the refs in order.
		want []string
		// sort is the order.
		sort PlaylistSort
	}{
		{name: "source", sort: PlaylistSourceOrder, want: []string{"p1", "p2", "p3", "p5", "p4"}},
		{name: "added", sort: PlaylistAdded, want: []string{"p3", "p2", "p1", "p4", "p5"}},
		{name: "name", sort: PlaylistName, want: []string{"p4", "p5", "p2", "p3", "p1"}},
		{name: "changed", sort: PlaylistChanged, want: []string{"p1", "p3", "p2", "p4", "p5"}},
		{name: "tracks", sort: PlaylistTracks, want: []string{"p1", "p2", "p3", "p4", "p5"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			sorted, err := SortPlaylists(sourcePlaylists(), PlaylistQuery{Sort: tt.sort})
			require.NoError(t, err)

			got := make([]string, 0, len(sorted))
			for i := range sorted {
				got = append(got, sorted[i].Ref)
			}

			assert.Equal(t, tt.want, got)
		})
	}
}

// TestSortPlaylistsReversed covers each order gofi applies run the other way: the oldest first,
// names Z to A, the least recently changed first and the fewest tracks first. Ties still fall to
// the names and refs as before, and an undated playlist comes last either way.
func TestSortPlaylistsReversed(t *testing.T) {
	t.Parallel()

	refs := func(lists []DatedPlaylist, sort PlaylistSort) []string {
		sorted, err := SortPlaylists(lists, PlaylistQuery{Sort: sort, Reversed: true})
		require.NoError(t, err)

		got := make([]string, 0, len(sorted))
		for i := range sorted {
			got = append(got, sorted[i].Ref)
		}

		return got
	}

	assert.Equal(t, []string{"p4", "p5", "p1", "p2", "p3"}, refs(sourcePlaylists(), PlaylistAdded))
	assert.Equal(t, []string{"p1", "p3", "p2", "p4", "p5"}, refs(sourcePlaylists(), PlaylistName))
	assert.Equal(t, []string{"p4", "p5", "p2", "p3", "p1"}, refs(sourcePlaylists(), PlaylistChanged))
	assert.Equal(t, []string{"p4", "p5", "p3", "p2", "p1"}, refs(sourcePlaylists(), PlaylistTracks))

	undated := append(sourcePlaylists(), DatedPlaylist{Playlist: Playlist{Ref: "p6", Title: "Zero"}})
	assert.Equal(t, "p6", refs(undated, PlaylistAdded)[5], "an undated playlist comes last the other way")

	forward, err := SortPlaylists(undated, PlaylistQuery{Sort: PlaylistAdded})
	require.NoError(t, err)
	assert.Equal(t, "p6", forward[5].Ref, "and its own way")
}

// TestSortPlaylistsUnknownSort covers a value that is no playlist order being refused.
func TestSortPlaylistsUnknownSort(t *testing.T) {
	t.Parallel()

	_, err := SortPlaylists(sourcePlaylists(), PlaylistQuery{Sort: PlaylistSort(0)})
	require.ErrorIs(t, err, ErrUnsupportedSort)
}

// TestSortGenres covers a genre menu's order: names ignoring case and then exactly, each once.
func TestSortGenres(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{"ambient", "Jazz", "jazz", "Trip hop"},
		SortGenres([]string{"Trip hop", "jazz", "Jazz", "ambient", "Trip hop", "jazz"}))
	assert.Empty(t, SortGenres(nil))
}
