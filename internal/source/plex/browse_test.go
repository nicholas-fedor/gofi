// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"context"
	"io"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source/plex/pms"
)

// TestServerAlbums covers the walk across two music libraries:
//   - Pages that start in either, cross from one to the next, or run past the end.
//   - Each library asked once per page, with its place in the page carried over from the counts
//     before it.
//   - The total summed.
//   - An artist's albums cut from one call.
//   - The refusals.
func TestServerAlbums(t *testing.T) {
	t.Parallel()

	// tests lists each album page asked for and the listings it should cost in each library.
	tests := []struct {
		// name names the case.
		name string
		// wantErr is the error the page should fail with, or nil.
		wantErr error
		// wantText is what the page's failure says, or "" when wantErr says what it is.
		wantText string
		// want are the Refs of the albums on the page.
		want []string
		// first is the start and size of each listing of the first library.
		first [][2]string
		// second is the start and size of each listing of the second library.
		second [][2]string
		// query is the page asked for.
		query catalog.AlbumQuery
		// total is how many albums the listing holds.
		total int
	}{
		{
			name: "first page", query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 2},
			want: []string{"320", "321"}, total: 5,
			first: [][2]string{{"0", "2"}}, second: [][2]string{{"0", "1"}},
		},
		{
			name: "page across the libraries", query: catalog.AlbumQuery{Artist: "", Offset: 2, Limit: 2},
			want: []string{"322", "420"}, total: 5,
			first: [][2]string{{"2", "2"}}, second: [][2]string{{"0", "1"}},
		},
		{
			name: "page in the second library", query: catalog.AlbumQuery{Artist: "", Offset: 3, Limit: 5},
			want: []string{"420", "421"}, total: 5,
			first: [][2]string{{"3", "5"}}, second: [][2]string{{"0", "5"}},
		},
		{
			name: "every album", query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 10},
			want: []string{"320", "321", "322", "420", "421"}, total: 5,
			first: [][2]string{{"0", "10"}}, second: [][2]string{{"0", "7"}},
		},
		{
			name: "past the end", query: catalog.AlbumQuery{Artist: "", Offset: 50, Limit: 2},
			want: []string{}, total: 5,
			first: [][2]string{{"50", "2"}}, second: [][2]string{{"47", "2"}},
		},
		{
			name: "artist's albums", query: catalog.AlbumQuery{Artist: "310", Offset: 0, Limit: 10},
			want: []string{"320", "321"}, total: 2, first: [][2]string{}, second: [][2]string{},
		},
		{
			name: "page of an artist's albums", query: catalog.AlbumQuery{Artist: "310", Offset: 1, Limit: 1},
			want: []string{"321"}, total: 2, first: [][2]string{}, second: [][2]string{},
		},
		{
			name: "past an artist's albums", query: catalog.AlbumQuery{Artist: "311", Offset: 2, Limit: 5},
			want: []string{}, total: 1, first: [][2]string{}, second: [][2]string{},
		},
		{
			name: "artist that is not a rating key", query: catalog.AlbumQuery{Artist: "abc", Offset: 0, Limit: 5},
			wantText: badKey, first: [][2]string{}, second: [][2]string{},
		},
		{
			name: "unknown artist", query: catalog.AlbumQuery{Artist: "399", Offset: 0, Limit: 5},
			wantErr: pms.ErrNotFound, first: [][2]string{}, second: [][2]string{},
		},
		{
			name: "negative offset", query: catalog.AlbumQuery{Artist: "", Offset: -1, Limit: 5},
			wantErr: catalog.ErrBadAlbumQuery, first: [][2]string{}, second: [][2]string{},
		},
		{
			name: "empty page", query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 0},
			wantErr: catalog.ErrBadAlbumQuery, first: [][2]string{}, second: [][2]string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count, _ := countedServer(t, [2]int{3, 2})

			page, err := server.Albums(t.Context(), tt.query)
			assert.Equal(t, tt.first, pageAt(t, count, plexFirst))
			assert.Equal(t, tt.second, pageAt(t, count, plexSecond))

			if tt.wantText != "" {
				require.ErrorContains(t, err, tt.wantText)

				return
			}

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, refs(page.Items))
			assert.Equal(t, tt.total, page.Total)

			if tt.query.Artist == "" {
				assert.Equal(t, 1, count.calls(plexSections), "each page lists the libraries once")
			}
		})
	}
}

// TestServerAlbumsCarryKey covers an album becoming a listed album with the source key and its
// rating key as its ref. It has the details the listing gives, including its first genre and when
// the server added it.
func TestServerAlbumsCarryKey(t *testing.T) {
	t.Parallel()

	server, _, _ := countedServer(t, [2]int{1, 0})

	page, err := server.Albums(t.Context(), catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 5})
	require.NoError(t, err)
	assert.Equal(t, catalog.Page[catalog.Album]{
		Items: []catalog.Album{{
			Source: plexKey, Ref: "320", Title: "Album 3-0", Artist: "Artist 3-0", ArtistRef: "310", Genre: "Trip Hop",
			Added: time.Unix(1_700_000_000, 0), Year: 1998, Tracks: 2, Duration: 2 * time.Minute,
		}},
		Total: 1,
	}, page)
}

// sortsAt reads the sort of each counted listing of path.
//
// Parameters:
//   - t: the test.
//   - count: the counted requests.
//   - path: the listing's path.
//
// Returns:
//   - []string: the sort of each listing, in order.
func sortsAt(t *testing.T, count *counter, path string) []string {
	t.Helper()

	sorts := make([]string, 0, count.calls(path))

	for _, sent := range count.sent(path) {
		query, err := url.ParseQuery(sent)
		require.NoError(t, err)

		sorts = append(sorts, query.Get("sort"))
	}

	return sorts
}

// TestServerAlbumsSorted covers each order of the walk across two music libraries.
//
// It checks the sort each library is asked for, and its albums in that order, the first library's
// before the second's. Album 3-10 sorts by name before Album 3-2, also in the year order, since
// every album shares a year. The fake's play counts are each album's number modulo 3.
func TestServerAlbumsSorted(t *testing.T) {
	t.Parallel()

	byName := []string{"320", "321", "3210", "3211", "322", "323", "324", "325", "326", "327", "328", "329", "420", "421"}
	made := []string{"320", "321", "322", "323", "324", "325", "326", "327", "328", "329", "3210", "3211", "420", "421"}

	// tests lists each order, the sort it sends, and the albums it returns.
	tests := []struct {
		// param is the sort parameter each library should be asked for.
		param string
		// want are the Refs of the albums listed.
		want []string
		// sort is the order asked for.
		sort catalog.AlbumSort
	}{
		{sort: catalog.SortAdded, param: "addedAt:desc", want: made},
		{sort: catalog.SortName, param: "titleSort", want: byName},
		{
			sort: catalog.SortArtist, param: "artist.titleSort,album.titleSort,album.index,album.id,album.originallyAvailableAt",
			want: made,
		},
		{sort: catalog.SortYear, param: "year,titleSort", want: byName},
		{
			sort: catalog.SortPlays, param: "viewCount:desc",
			want: []string{"322", "325", "328", "3211", "321", "324", "327", "3210", "320", "323", "326", "329", "421", "420"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.sort.String(), func(t *testing.T) {
			t.Parallel()

			server, count, _ := countedServer(t, [2]int{12, 2})

			page, err := server.Albums(t.Context(), catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 20, Sort: tt.sort})
			require.NoError(t, err)
			assert.Equal(t, tt.want, refs(page.Items))
			assert.Equal(t, 14, page.Total)
			assert.Equal(t, []string{tt.param}, sortsAt(t, count, plexFirst))
			assert.Equal(t, []string{tt.param}, sortsAt(t, count, plexSecond))
		})
	}
}

// TestServerArtistAlbumsSorted covers each order of one artist's albums.
//
// One children call returns them in the server's order, and gofi sorts them itself with no library
// listing. The most played order puts Album 3-11, played twice, before Album 3-10, played once. A
// random order is one sample of the artist's albums, whose total is its own size.
func TestServerArtistAlbumsSorted(t *testing.T) {
	t.Parallel()

	// tests lists each order and the albums it returns.
	tests := []struct {
		// want are the Refs of the albums on the page.
		want []string
		// sort is the order asked for.
		sort catalog.AlbumSort
	}{
		{sort: catalog.SortAdded, want: []string{"3210", "3211"}},
		{sort: catalog.SortName, want: []string{"3210", "3211"}},
		{sort: catalog.SortArtist, want: []string{"3210", "3211"}},
		{sort: catalog.SortYear, want: []string{"3210", "3211"}},
		{sort: catalog.SortPlays, want: []string{"3211", "3210"}},
	}

	for _, tt := range tests {
		t.Run(tt.sort.String(), func(t *testing.T) {
			t.Parallel()

			server, count, _ := countedServer(t, [2]int{12, 2})

			page, err := server.Albums(t.Context(), catalog.AlbumQuery{Artist: "315", Offset: 0, Limit: 5, Sort: tt.sort})
			require.NoError(t, err)
			assert.Equal(t, tt.want, refs(page.Items))
			assert.Equal(t, 2, page.Total)
			assert.Equal(t, 1, count.calls("/library/metadata/315/children"))
			assert.Zero(t, count.calls(plexFirst))
		})
	}

	t.Run("random", func(t *testing.T) {
		t.Parallel()

		server, _, _ := countedServer(t, [2]int{12, 2})

		page, err := server.Albums(t.Context(), catalog.AlbumQuery{Artist: "315", Offset: 0, Limit: 1, Sort: catalog.SortRandom})
		require.NoError(t, err)
		require.Len(t, page.Items, 1)
		assert.Contains(t, []string{"3210", "3211"}, page.Items[0].Ref)
		assert.Equal(t, 1, page.Total)
	})
}

// TestServerAlbumsRandom covers a random listing drawing its one sample from every music
// library:
//   - Each library asked once from the top for up to the whole page.
//   - The albums shuffled together and cut to the page.
//   - A total that counts the sample.
//   - No request at all for a page past it or an order that names none.
func TestServerAlbumsRandom(t *testing.T) {
	t.Parallel()

	every := []string{"320", "321", "322", "420", "421"}

	t.Run("sample", func(t *testing.T) {
		t.Parallel()

		server, count, _ := countedServer(t, [2]int{3, 2})

		page, err := server.Albums(t.Context(), catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 4, Sort: catalog.SortRandom})
		require.NoError(t, err)
		require.Len(t, page.Items, 4)
		assert.Equal(t, 4, page.Total)
		assert.Subset(t, every, refs(page.Items))
		assert.Len(t, slices.Compact(slices.Sorted(slices.Values(refs(page.Items)))), 4, "no album twice")
		assert.Equal(t, [][2]string{{"0", "4"}}, pageAt(t, count, plexFirst))
		assert.Equal(t, [][2]string{{"0", "4"}}, pageAt(t, count, plexSecond))
		assert.Equal(t, []string{"random"}, sortsAt(t, count, plexSecond))
	})

	t.Run("every album", func(t *testing.T) {
		t.Parallel()

		server, _, _ := countedServer(t, [2]int{3, 2})

		page, err := server.Albums(t.Context(), catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 10, Sort: catalog.SortRandom})
		require.NoError(t, err)
		assert.ElementsMatch(t, every, refs(page.Items))
		assert.Equal(t, 5, page.Total)
	})

	// tests lists the pages that cost no request.
	tests := []struct {
		// name names the case.
		name string
		// query is the page asked for.
		query catalog.AlbumQuery
	}{
		{name: "past the sample", query: catalog.AlbumQuery{Artist: "", Offset: 4, Limit: 4, Sort: catalog.SortRandom}},
		{name: "past an artist's sample", query: catalog.AlbumQuery{Artist: "310", Offset: 1, Limit: 4, Sort: catalog.SortRandom}},
		{name: "unknown order", query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 4, Sort: catalog.AlbumSort(99)}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count, _ := countedServer(t, [2]int{3, 2})

			page, err := server.Albums(t.Context(), tt.query)
			assert.Zero(t, count.total())

			if tt.query.Sort != catalog.SortRandom {
				require.ErrorIs(t, err, catalog.ErrUnsupportedSort)

				return
			}

			require.NoError(t, err)
			assert.Empty(t, page.Items)
			assert.Equal(t, catalog.TotalUnknown, page.Total)
		})
	}
}

// TestServerBrowseFailures covers a call failing partway through.
//
// A library that cannot be listed fails the whole page, a failed lookup of the files fails the
// search, and a failed lookup of the streams fails the album's tracks. The error says what was
// being listed without carrying the server's token.
func TestServerBrowseFailures(t *testing.T) {
	t.Parallel()

	// tests lists each request the server refuses and the call it fails.
	tests := []struct {
		// name names the case.
		name string
		// refused is the path the server refuses.
		refused string
		// call makes the call that sends the refused request and returns its error.
		call func(context.Context, *server) error
		// want is text the error should hold.
		want string
	}{
		{
			name: "second library", refused: plexSecond, want: "list albums",
			call: func(ctx context.Context, server *server) error {
				_, err := server.Albums(ctx, catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 5})

				return err
			},
		},
		{
			name: "libraries", refused: plexSections, want: plexSections,
			call: func(ctx context.Context, server *server) error {
				_, err := server.Albums(ctx, catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 5})

				return err
			},
		},
		{
			name: "files of the matching tracks", refused: "/library/metadata/330,331", want: "/library/metadata",
			call: func(ctx context.Context, server *server) error {
				_, err := server.Search(ctx, "3-0", catalog.KindAll, 5)

				return err
			},
		},
		{
			name: "streams of the album's tracks", refused: "/library/metadata/332,333", want: "/library/metadata",
			call: func(ctx context.Context, server *server) error {
				_, err := server.AlbumTracks(ctx, "321")

				return err
			},
		},
		{
			name: "search", refused: "/hubs/search", want: "/hubs/search",
			call: func(ctx context.Context, server *server) error {
				_, err := server.Search(ctx, "3-0", catalog.KindAll, 5)

				return err
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count, _ := countedServer(t, [2]int{3, 2})
			count.refuse(tt.refused)

			err := tt.call(t.Context(), server)
			require.ErrorContains(t, err, tt.want)
			assert.NotContains(t, err.Error(), "server-token", "the stored token stays out of errors")
			assert.NotContains(t, err.Error(), "transient-", "a transient token stays out of errors")
			assert.Equal(t, 1, count.calls(tt.refused), "a failure is not retried")
		})
	}
}

// TestServerAlbumTracks covers an album's tracks, each of which has:
//   - Its rating key as its ref.
//   - The source key.
//   - The album's hoisted details and rating key.
//   - Its disc and track numbers.
//   - The bit depth, sample rate, and gain data of its own streams, which one lookup of every track
//     fills in since the listing leaves them out, so one lookup of every track fills them in.
//
// It also covers the first one playing, and the refs that list nothing or fail.
func TestServerAlbumTracks(t *testing.T) {
	t.Parallel()

	server, count, _ := countedServer(t, [2]int{2, 0})
	ctx := t.Context()

	tracks, err := server.AlbumTracks(ctx, "321")
	require.NoError(t, err)
	assert.Equal(t, []catalog.Track{
		{
			Source: plexKey, Ref: "332", Title: "Track 3-1-1", Artist: "Artist 3-0", ArtistRef: "310",
			Album: "Album 3-1", AlbumRef: "321", Format: plexStreamed, Gain: plexAnalyzed, Year: 1998, Disc: 1,
			Number: 1, Duration: time.Minute,
		},
		{
			Source: plexKey, Ref: "333", Title: "Track 3-1-2", Artist: "Artist 3-0", ArtistRef: "310",
			Album: "Album 3-1", AlbumRef: "321", Format: plexStreamed, Gain: plexAnalyzedSecond, Year: 1998,
			Disc: 1, Number: 2, Duration: time.Minute,
		},
	}, tracks)
	assert.Equal(t, 1, count.calls("/library/metadata/321/children"))
	assert.Equal(t, 1, count.calls("/library/metadata/332,333"), "one lookup fills in every track's streams")

	item := queue.ItemOf(tracks[0])

	stream, err := server.Source().Open(ctx, item.Ref)
	require.NoError(t, err)

	body, err := io.ReadAll(stream.Body)
	require.NoError(t, err)
	require.NoError(t, stream.Body.Close())
	assert.Equal(t, "fLaC", string(body))

	tracks, err = server.AlbumTracks(ctx, "330")
	require.NoError(t, err)
	assert.Empty(t, tracks, "a track has no tracks of its own")

	_, err = server.AlbumTracks(ctx, "399")
	require.ErrorIs(t, err, pms.ErrNotFound)

	_, err = server.AlbumTracks(ctx, "../identity")
	require.ErrorContains(t, err, badKey)
}

// TestServerAlbumSortTitle covers an album keeping the title the server sorts it under.
func TestServerAlbumSortTitle(t *testing.T) {
	t.Parallel()

	server := &server{key: plexKey}

	album := server.album(&pms.Metadata{RatingKey: "1", Title: "The Wall", TitleSort: "Wall"})
	assert.Equal(t, "Wall", album.SortTitle)
}

// TestServerServerTrack covers a track keeping its artist's rating key as its artist ref, and a
// track without a file, or with a file that has no key, being left out, since it cannot be opened.
func TestServerServerTrack(t *testing.T) {
	t.Parallel()

	server := &server{key: plexKey}

	track, ok := server.track(&pms.Metadata{
		RatingKey: "9", GrandparentRatingKey: "3", Title: "Exchange",
		Media: []pms.Media{{Part: []pms.Part{{Key: "/library/parts/9/1/file.flac"}}}},
	})
	assert.True(t, ok)
	assert.Equal(t, "9", track.Ref)
	assert.Equal(t, "3", track.ArtistRef)

	_, ok = server.track(&pms.Metadata{RatingKey: "9", Title: "Exchange"})
	assert.False(t, ok, "no file")

	_, ok = server.track(&pms.Metadata{RatingKey: "9", Title: "Exchange", Media: []pms.Media{{Part: []pms.Part{{}}}}})
	assert.False(t, ok, "a file without a key")
}

// TestServerSearch covers the hubs search:
//   - One hubs search of each music library, after the one call that lists the libraries.
//   - The artists, albums, and tracks found, each with the source key, in the libraries' order.
//   - The tracks it returns without files getting them in one batch call, along with the streams
//     that give their bit depth, sample rate, and gain data.
//   - The limit.
//   - Queries that send nothing.
func TestServerSearch(t *testing.T) {
	t.Parallel()

	// tests lists each search and the requests it should send.
	tests := []struct {
		// name names the case.
		name string
		// query is the search text.
		query string
		// batch is the path of the call that fetches the tracks' files, or "" for none.
		batch string
		// want are the matches.
		want catalog.Results
		// limit is the most matches of each kind.
		limit int
		// searches is how many hubs searches should be sent.
		searches int
	}{
		{
			name: "every kind", query: "3-0", limit: 5, searches: 2, batch: "/library/metadata/330,331",
			want: catalog.Results{
				Artists: []catalog.Artist{{Source: plexKey, Ref: "310", Name: "Artist 3-0", Albums: 0}},
				Albums: []catalog.Album{{
					Source: plexKey, Ref: "320", Title: "Album 3-0", Artist: "Artist 3-0", ArtistRef: "310", Genre: "Trip Hop",
					Added: time.Unix(1_700_000_000, 0), Year: 1998, Tracks: 2, Duration: 2 * time.Minute,
				}},
				Tracks: []catalog.Track{
					{
						Source: plexKey, Ref: "330", Title: "Track 3-0-1",
						Artist: "Artist 3-0", ArtistRef: "310", Album: "Album 3-0", AlbumRef: "320", Format: plexStreamed, Gain: plexAnalyzed,
						Year: 1998, Disc: 1,
						Number: 1, Duration: time.Minute,
					},
					{
						Source: plexKey, Ref: "331", Title: "Track 3-0-2",
						Artist: "Artist 3-0", ArtistRef: "310", Album: "Album 3-0", AlbumRef: "320", Format: plexStreamed,
						Gain: plexAnalyzedSecond,
						Year: 1998, Disc: 1,
						Number: 2, Duration: time.Minute,
					},
				},
			},
		},
		{
			name: "limit", query: "track", limit: 1, searches: 2, batch: "/library/metadata/330",
			want: catalog.Results{
				Artists: []catalog.Artist{}, Albums: []catalog.Album{},
				Tracks: []catalog.Track{{
					Source: plexKey, Ref: "330", Title: "Track 3-0-1",
					Artist: "Artist 3-0", ArtistRef: "310", Album: "Album 3-0", AlbumRef: "320", Format: plexStreamed, Gain: plexAnalyzed,
					Year: 1998, Disc: 1,
					Number: 1, Duration: time.Minute,
				}},
			},
		},
		{
			name: "no tracks", query: "artist", limit: 5, searches: 2,
			want: catalog.Results{
				Artists: []catalog.Artist{
					{Source: plexKey, Ref: "310", Name: "Artist 3-0", Albums: 0},
					{Source: plexKey, Ref: "311", Name: "Artist 3-1", Albums: 0},
					{Source: plexKey, Ref: "410", Name: "Artist 4-0", Albums: 0},
				},
				Albums: []catalog.Album{}, Tracks: []catalog.Track{},
			},
		},
		{
			name: "no match", query: "zebra", limit: 5, searches: 2,
			want: catalog.Results{Artists: []catalog.Artist{}, Albums: []catalog.Album{}, Tracks: []catalog.Track{}},
		},
		{name: "blank query", query: "  ", limit: 5, want: catalog.Results{}},
		{name: "no limit", query: "3-0", limit: 0, want: catalog.Results{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count, _ := countedServer(t, [2]int{3, 2})

			results, err := server.Search(t.Context(), tt.query, catalog.KindAll, tt.limit)
			require.NoError(t, err)
			assert.Equal(t, tt.want, results)
			assert.Equal(t, tt.searches, count.calls("/hubs/search"))

			for i, sent := range count.sent("/hubs/search") {
				assert.Contains(t, sent, "sectionId="+[]string{"3", "4"}[i], "each search names its library")
			}

			lookups := 0
			if tt.batch != "" {
				lookups = 1
				assert.Equal(t, 1, count.calls(tt.batch), "one call fetches every missing file")
			}

			// The trade for a transient token and the list of libraries are the only other requests.
			assert.Equal(t, tt.searches+lookups+2*min(tt.searches, 1), count.total())
		})
	}
}

// TestServerSearchKind covers a search of one kind.
//
// It asks the server only what that kind needs. A search of artists or of albums sends the hubs
// searches alone, and a search of tracks or of every kind also the call that fetches the tracks'
// files. A search of playlists sends nothing, since gofi shows no Plex playlists among the matches.
func TestServerSearchKind(t *testing.T) {
	t.Parallel()

	// tests lists each kind and the requests a search of it should send.
	tests := []struct {
		// name names the case.
		name string
		// kind is the kind searched for.
		kind catalog.Kind
		// searches is how many hubs searches should be sent.
		searches int
		// lookups is how many calls should fetch the tracks' files.
		lookups int
		// artists is how many artists the search should find.
		artists int
		// albums is how many albums the search should find.
		albums int
		// tracks is how many tracks the search should find.
		tracks int
	}{
		{name: "every kind", kind: catalog.KindAll, searches: 2, lookups: 1, artists: 1, albums: 1, tracks: 2},
		{name: "artists", kind: catalog.KindArtists, searches: 2, lookups: 0, artists: 1, albums: 1, tracks: 0},
		{name: "albums", kind: catalog.KindAlbums, searches: 2, lookups: 0, artists: 1, albums: 1, tracks: 0},
		{name: "tracks", kind: catalog.KindTracks, searches: 2, lookups: 1, artists: 1, albums: 1, tracks: 2},
		{name: "playlists", kind: catalog.KindPlaylists, searches: 0, lookups: 0, artists: 0, albums: 0, tracks: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count, _ := countedServer(t, [2]int{3, 2})

			results, err := server.Search(t.Context(), "3-0", tt.kind, 5)
			require.NoError(t, err)
			assert.Len(t, results.Artists, tt.artists)
			assert.Len(t, results.Albums, tt.albums)
			assert.Len(t, results.Tracks, tt.tracks)
			assert.Equal(t, tt.searches, count.calls("/hubs/search"))
			assert.Equal(t, tt.lookups, count.calls("/library/metadata/330,331"))

			// The trade for a transient token is the only other request.
			assert.Equal(t, tt.searches+tt.lookups+2*min(tt.searches, 1), count.total())
		})
	}
}

// TestServerFormat covers:
//   - A track's codec falling back from its encoding's to its audio stream's and then to its
//     container.
//   - Its bitrate falling back from its encoding's to its audio stream's.
//   - A track without a file.
func TestServerFormat(t *testing.T) {
	t.Parallel()

	stream := pms.Stream{Codec: "alac", StreamType: 2, BitDepth: 24, SamplingRate: 48000, Bitrate: 2116}
	track := pms.Metadata{Media: []pms.Media{{Part: []pms.Part{{Key: "/p", Container: "m4a", Stream: []pms.Stream{stream}}}}}}
	assert.Equal(t, audio.Format{Codec: "ALAC", BitDepth: 24, SampleRate: 48000, Bitrate: 2116}, plexFormat(&track))

	track.Media[0].Bitrate = 2120
	assert.Equal(t, 2120, plexFormat(&track).Bitrate, "the encoding's bitrate comes first")

	track.Media[0].Bitrate = -5
	track.Media[0].Part[0].Stream = nil
	assert.Equal(t, audio.Format{Codec: "M4A", BitDepth: 0, SampleRate: 0, Bitrate: 0}, plexFormat(&track))
	assert.Equal(t, audio.Format{}, plexFormat(&pms.Metadata{}))
}
