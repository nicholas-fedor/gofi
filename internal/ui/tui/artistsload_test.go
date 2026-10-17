// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// artistsBrowser is a source's browser that lists artists, their albums and the albums' tracks
// from memory, and records what it is asked. Its calls fail with the context's error once the
// context ends, as a server's would.
type artistsBrowser struct {
	// err fails every call when set.
	err error
	// artists holds the artists, sorted by name.
	artists []sources.Artist
	// albums holds the albums of each artist, by the artist's Ref.
	albums map[string][]sources.Album
	// tracks holds the tracks of each album, by the album's Ref.
	tracks map[string][]sources.Track
	// artistQueries records the artist queries, in order.
	artistQueries []sources.ListQuery
	// albumQueries records the album queries, in order.
	albumQueries []sources.AlbumQuery
	// trackRefs records the album refs AlbumTracks was asked for, in order.
	trackRefs []string
	// total is the total Artists reports, or [sources.TotalUnknown].
	total int
}

// artistsTracksFailBrowser is a browser whose albums list but whose tracks never do, as a source that
// goes away between the two calls would.
type artistsTracksFailBrowser struct {
	*artistsBrowser
}

// Listings the Artists board shows.
const (
	// artistsBoardCount is the number of artists the Artists board reports for the local files.
	artistsBoardCount = 336
	// artistsBoardArtistRow is the row of Massive Attack in the board's artist listing.
	artistsBoardArtistRow = 14
	// artistsBoardAlbumRow is the row of Mezzanine in Massive Attack's albums.
	artistsBoardAlbumRow = 2
)

// artistsBrowser serves the Artists view tests.
var _ sources.ArtistBrowser = (*artistsBrowser)(nil)

// AlbumTracks records the call and returns the album's tracks.
//
// Parameters:
//   - ctx: the context, which fails the call once it ends.
//   - album: the album's ref, which is recorded.
//
// Returns:
//   - []sources.Track: the tracks.
//   - error: the context's error, or err.
func (b *artistsBrowser) AlbumTracks(ctx context.Context, album string) ([]sources.Track, error) {
	b.trackRefs = append(b.trackRefs, album)

	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	if b.err != nil {
		return nil, b.err
	}

	return b.tracks[album], nil
}

// Albums records the query and returns its page of the artist's albums, with their count as the
// total.
//
// Parameters:
//   - ctx: the context, which fails the call once it ends.
//   - q: the page, which is recorded.
//
// Returns:
//   - sources.Page[sources.Album]: the page.
//   - error: the context's error, or err.
func (b *artistsBrowser) Albums(ctx context.Context, q sources.AlbumQuery) (sources.Page[sources.Album], error) {
	b.albumQueries = append(b.albumQueries, q)

	if ctx.Err() != nil {
		return sources.Page[sources.Album]{Items: nil, Total: 0}, ctx.Err()
	}

	if b.err != nil {
		return sources.Page[sources.Album]{Items: nil, Total: 0}, b.err
	}

	listing := b.albums[q.Artist]
	first := min(q.Offset, len(listing))
	last := min(first+q.Limit, len(listing))

	return sources.Page[sources.Album]{Items: listing[first:last], Total: len(listing)}, nil
}

// Artists records the query and returns its page of the artists, with total as its total.
//
// Parameters:
//   - ctx: the context, which fails the call once it ends.
//   - q: the page, which is recorded.
//
// Returns:
//   - sources.Page[sources.Artist]: the page.
//   - error: the context's error, or err.
func (b *artistsBrowser) Artists(ctx context.Context, q sources.ListQuery) (sources.Page[sources.Artist], error) {
	b.artistQueries = append(b.artistQueries, q)

	if ctx.Err() != nil {
		return sources.Page[sources.Artist]{Items: nil, Total: 0}, ctx.Err()
	}

	if b.err != nil {
		return sources.Page[sources.Artist]{Items: nil, Total: 0}, b.err
	}

	first := min(q.Offset, len(b.artists))
	last := min(first+q.Limit, len(b.artists))

	return sources.Page[sources.Artist]{Items: b.artists[first:last], Total: b.total}, nil
}

// AlbumTracks fails.
//
// Parameters:
//   - ctx: the context, unused.
//   - album: the album's ref, unused.
//
// Returns:
//   - []sources.Track: nil.
//   - error: errWindowLoad.
func (b *artistsTracksFailBrowser) AlbumTracks(_ context.Context, _ string) ([]sources.Track, error) {
	return nil, errWindowLoad
}

// artistsBoardBrowser returns the local files as the Artists board lists them: 24 named artists padded
// to the board's count, Massive Attack's five albums, and the eleven tracks of Mezzanine.
func artistsBoardBrowser() *artistsBrowser {
	// names lists the artists the board shows, in order.
	names := []string{
		"Air", "Aphex Twin", "A Tribe Called Quest", "The Avalanches", "Björk", "Boards of Canada", "Brian Eno",
		"Burial", "Cocteau Twins", "Daft Punk", "DJ Shadow", "Goldfrapp", "J Dilla", "Kate Bush", "Massive Attack",
		"MF DOOM", "My Bloody Valentine", "Nick Drake", "Portishead", "Radiohead", "Sigur Rós", "Stereolab",
		"Tricky", "Zero 7",
	}

	artists := make([]sources.Artist, 0, artistsBoardCount)
	for i := range artistsBoardCount {
		name := "Artist " + strconv.Itoa(i)
		if i < len(names) {
			name = names[i]
		}

		artists = append(artists, sources.Artist{Source: sources.LocalKey, Ref: "artist-" + strconv.Itoa(i), Name: name})
	}

	// named lists Massive Attack's albums with their years.
	named := []struct {
		title string
		year  int
	}{
		{"Blue Lines", 1991},
		{"Protection", 1994},
		{"Mezzanine", 1998},
		{"100th Window", 2003},
		{"Heligoland", 2010},
	}

	albums := make([]sources.Album, 0, len(named))
	for i, album := range named {
		albums = append(albums, sources.Album{
			Source: sources.LocalKey, Ref: "album-" + strconv.Itoa(i), Title: album.title, Artist: "Massive Attack",
			Year: album.year,
		})
	}

	return &artistsBrowser{
		err: nil, artists: artists,
		albums:        map[string][]sources.Album{"artist-" + strconv.Itoa(artistsBoardArtistRow): albums},
		tracks:        map[string][]sources.Track{"album-" + strconv.Itoa(artistsBoardAlbumRow): artistsMezzanineTracks()},
		artistQueries: nil, albumQueries: nil, trackRefs: nil, total: artistsBoardCount,
	}
}

// artistsMezzanineTracks returns the eleven tracks of Mezzanine the board lists, each with its own Ref.
func artistsMezzanineTracks() []sources.Track {
	// lengths lists the track lengths in order.
	lengths := []struct {
		title string
		m, s  int
	}{
		{"Angel", 6, 18},
		{"Risingson", 4, 58},
		{"Teardrop", 5, 29},
		{"Inertia Creeps", 5, 56},
		{"Exchange", 4, 11},
		{"Dissolved Girl", 6, 5},
		{"Man Next Door", 5, 55},
		{"Black Milk", 6, 20},
		{"Mezzanine", 5, 54},
		{"Group Four", 8, 13},
		{"(Exchange)", 4, 12},
	}

	tracks := make([]sources.Track, 0, len(lengths))
	for i, track := range lengths {
		tracks = append(tracks, sources.Track{
			Source: sources.LocalKey, Ref: "mezzanine-" + strconv.Itoa(i+1), Title: track.title, Artist: "Massive Attack",
			Album: "Mezzanine", Year: 1998, Disc: 1, Number: i + 1, Duration: mmss(track.m, track.s),
		})
	}

	return tracks
}

// TestArtistsAsk covers the commands asking for a page of artists, a page of the picked
// artist's albums in the order of an artist's albums, and the picked album's tracks, each
// delivering what it was asked with the generation, source, index and pick it was asked for, or
// the wrapped error.
func TestArtistsAsk(t *testing.T) {
	t.Parallel()

	s, _, files := artistsBoardState(t)

	page, ok := s.askArtists(t.Context(), 1)().(artistsPageMsg)
	require.True(t, ok)
	require.NoError(t, page.err)
	assert.Equal(t, "Artist 100", page.page.Items[0].Name)
	assert.Equal(t, artistsPageMsg{err: nil, key: sources.LocalKey, page: page.page, index: 1, gen: s.gen}, page)
	assert.Equal(t, sources.ListQuery{Offset: paging.DefaultPageSize, Limit: paging.DefaultPageSize}, files.artistQueries[1])

	albums, ok := s.askAlbums(0)().(artistsAlbumsMsg)
	require.True(t, ok)
	assert.Len(t, albums.page.Items, 5)
	assert.Equal(t, s.artist.seq, albums.seq)
	assert.Equal(t, sources.AlbumQuery{Artist: "artist-14", Offset: 0, Limit: paging.DefaultPageSize, Sort: sources.SortYear},
		files.albumQueries[len(files.albumQueries)-1], "an artist's albums list by year, as the Albums tab lists them")

	tracks, ok := s.askTracks()().(artistsTracksMsg)
	require.True(t, ok)
	assert.Len(t, tracks.tracks, 11)
	assert.Equal(t, s.album.seq, tracks.seq)

	files.err = errWindowLoad

	page, _ = s.askArtists(t.Context(), 0)().(artistsPageMsg)
	require.ErrorIs(t, page.err, errWindowLoad)
	require.ErrorContains(t, page.err, "load artists")

	albums, _ = s.askAlbums(0)().(artistsAlbumsMsg)
	require.ErrorContains(t, albums.err, "load albums")

	tracks, _ = s.askTracks()().(artistsTracksMsg)
	assert.ErrorContains(t, tracks.err, "load tracks")
}

// TestArtistsAlbumOrder covers the Albums column asking for an artist's albums in the order the
// sort menu keeps for one artist's albums, which the model shares with the view: year by
// default, an order chosen in its place, and recently added for an order the source does not
// offer.
func TestArtistsAlbumOrder(t *testing.T) {
	t.Parallel()

	s, _, files := artistsBoardState(t)
	asked := func() sources.AlbumSort {
		s.askAlbums(0)()

		return files.albumQueries[len(files.albumQueries)-1].Sort
	}

	assert.Equal(t, sources.SortYear, asked())

	s.sort.artist = sources.SortName
	assert.Equal(t, sources.SortName, asked())

	s.sort.artist = sources.SortPlays
	assert.Equal(t, sources.SortAdded, asked(), "the local files keep no play counts")

	m, _, _ := newCompactModel(t)
	assert.Same(t, &m.view.sort, m.view.artists.sort, "the view lists in the Albums tab's orders")
}

// TestArtistsAskCanceled covers the requests for a pick running under the pick's context, so a
// new pick cancels the requests of the one before it.
func TestArtistsAskCanceled(t *testing.T) {
	t.Parallel()

	s, _, _ := artistsBoardState(t)
	ask := s.askTracks()

	s.album.drop()

	tracks, ok := ask().(artistsTracksMsg)
	require.True(t, ok)
	assert.ErrorIs(t, tracks.err, context.Canceled)
}

// TestArtistsAllItems covers loading every track of an artist across pages of albums in the order
// asked for, stopping at a short page or at the total, and failing when an album or its tracks
// cannot be listed.
func TestArtistsAllItems(t *testing.T) {
	t.Parallel()

	files := artistsBoardBrowser()
	mezzanine := files.albums["artist-14"][artistsBoardAlbumRow]

	albums := make([]sources.Album, 0, paging.DefaultPageSize+1)
	for i := range paging.DefaultPageSize + 1 {
		album := mezzanine
		album.Ref = "copy-" + strconv.Itoa(i)
		albums = append(albums, album)
		files.tracks[album.Ref] = artistsMezzanineTracks()[:1]
	}

	files.albums["many"] = albums
	files.albums["exact"] = albums[:paging.DefaultPageSize]

	items, err := artistsAllItems(t.Context(), files, "many", sources.SortYear)
	require.NoError(t, err)
	assert.Len(t, items, paging.DefaultPageSize+1)
	assert.Equal(t, "Angel", items[0].Title)

	assert.Equal(t, sources.SortYear, files.albumQueries[len(files.albumQueries)-1].Sort)

	before := len(files.albumQueries)
	items, err = artistsAllItems(t.Context(), files, "exact", sources.SortName)
	require.NoError(t, err)
	assert.Len(t, items, paging.DefaultPageSize)
	assert.Len(t, files.albumQueries, before+1, "a full last page ends at the total")
	assert.Equal(t, sources.SortName, files.albumQueries[before].Sort, "the albums list in the order asked for")

	files.err = errWindowLoad

	_, err = artistsAllItems(t.Context(), files, "many", sources.SortYear)
	require.ErrorIs(t, err, errWindowLoad)
	require.ErrorContains(t, err, "load albums")

	files.err = nil

	_, err = artistsAllItems(t.Context(), &artistsTracksFailBrowser{artistsBrowser: files}, "many", sources.SortYear)
	require.ErrorIs(t, err, errWindowLoad)
	assert.ErrorContains(t, err, "load album")
}
