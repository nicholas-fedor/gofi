// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"bytes"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/plextest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx/httpxtest"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestServerListings covers the walk of the artist and track listings across two music
// libraries:
//   - Pages that start in either, cross from one to the next, or run past the end.
//   - Each library asked once per page for the listing's item type, with its place in the page
//     carried over from the counts before it.
//   - The total summed.
//   - The refusals, which send nothing.
func TestServerListings(t *testing.T) {
	t.Parallel()

	// tests lists each page asked of a server whose libraries have three and two albums. The first
	// has two artists and six tracks. The second has one artist and four tracks.
	tests := []struct {
		// list asks the server for the page and returns the Refs on it and the listing's total.
		list func(t *testing.T, server *server, query catalog.ListQuery) ([]string, int, error)
		// wantErr is the error the page should fail with, or nil.
		wantErr error
		// name names the case.
		name string
		// itemType is the item type each library listing requests.
		itemType string
		// want are the Refs on the page.
		want []string
		// first is the start and size of each listing of the first library.
		first [][2]string
		// second is the start and size of each listing of the second library.
		second [][2]string
		// query is the page asked for.
		query catalog.ListQuery
		// total is how many entries the listing holds.
		total int
	}{
		{
			name: "first page of artists", list: plexArtistRefs, itemType: "8",
			query: catalog.ListQuery{Offset: 0, Limit: 2}, want: []string{"310", "311"}, total: 3,
			first: [][2]string{{"0", "2"}}, second: [][2]string{{"0", "1"}},
		},
		{
			name: "artists across the libraries", list: plexArtistRefs, itemType: "8",
			query: catalog.ListQuery{Offset: 1, Limit: 2}, want: []string{"311", "410"}, total: 3,
			first: [][2]string{{"1", "2"}}, second: [][2]string{{"0", "1"}},
		},
		{
			name: "artists in the second library", list: plexArtistRefs, itemType: "8",
			query: catalog.ListQuery{Offset: 2, Limit: 5}, want: []string{"410"}, total: 3,
			first: [][2]string{{"2", "5"}}, second: [][2]string{{"0", "5"}},
		},
		{
			name: "past the artists", list: plexArtistRefs, itemType: "8",
			query: catalog.ListQuery{Offset: 9, Limit: 2}, want: []string{}, total: 3,
			first: [][2]string{{"9", "2"}}, second: [][2]string{{"7", "2"}},
		},
		{
			name: "tracks across the libraries", list: plexTrackRefs, itemType: "10",
			query: catalog.ListQuery{Offset: 4, Limit: 4},
			want:  []string{"334", "335", "430", "431"},
			total: 10, first: [][2]string{{"4", "4"}}, second: [][2]string{{"0", "2"}},
		},
		{
			name: "last tracks", list: plexTrackRefs, itemType: "10",
			query: catalog.ListQuery{Offset: 9, Limit: 4}, want: []string{"433"},
			total: 10, first: [][2]string{{"9", "4"}}, second: [][2]string{{"3", "4"}},
		},
		{
			name: "artists with a negative offset", list: plexArtistRefs,
			query: catalog.ListQuery{Offset: -1, Limit: 2}, wantErr: catalog.ErrBadListQuery,
			first: [][2]string{}, second: [][2]string{},
		},
		{
			name: "empty page of tracks", list: plexTrackRefs,
			query: catalog.ListQuery{Offset: 0, Limit: 0}, wantErr: catalog.ErrBadListQuery,
			first: [][2]string{}, second: [][2]string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count, _ := countedServer(t, [2]int{3, 2})

			got, total, err := tt.list(t, server, tt.query)
			assert.Equal(t, tt.first, pageAt(t, count, plexFirst))
			assert.Equal(t, tt.second, pageAt(t, count, plexSecond))

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Zero(t, count.calls(plexSections), "a refused page sends nothing")

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.total, total)
			assert.Equal(t, 1, count.calls(plexSections), "each page lists the libraries once")

			for _, sent := range append(count.sent(plexFirst), count.sent(plexSecond)...) {
				query, parseErr := url.ParseQuery(sent)
				require.NoError(t, parseErr)
				assert.Equal(t, tt.itemType, query.Get("type"))
			}
		})
	}
}

// TestServerSectionsKept covers the music libraries the server keeps between listings. Pages of
// artists and tracks list the libraries once, and Forget makes the next page list them again.
func TestServerSectionsKept(t *testing.T) {
	t.Parallel()

	server, count, _ := countedServer(t, [2]int{3, 2})

	for _, query := range []catalog.ListQuery{{Offset: 0, Limit: 2}, {Offset: 2, Limit: 2}} {
		_, _, err := plexArtistRefs(t, server, query)
		require.NoError(t, err)

		_, _, err = plexTrackRefs(t, server, query)
		require.NoError(t, err)
	}

	assert.Equal(t, 1, count.calls(plexSections), "the libraries are listed once")

	server.Forget()

	_, _, err := plexArtistRefs(t, server, catalog.ListQuery{Offset: 0, Limit: 2})
	require.NoError(t, err)
	assert.Equal(t, 2, count.calls(plexSections), "forgotten libraries are listed again")
}

// TestServerPagesConnect covers a page over the music libraries the server keeps. It takes a request of its
// own, so it tells that Plex answers.
func TestServerPagesConnect(t *testing.T) {
	t.Parallel()

	server, count, _ := countedServer(t, [2]int{3, 2})

	_, _, err := plexArtistRefs(t, server, catalog.ListQuery{Offset: 0, Limit: 2})
	require.NoError(t, err)

	conn := accounts.Served(&server.acct, "Plex", nil, server, nil)

	_, err = conn.Artists.Artists(t.Context(), catalog.ArtistQuery{Offset: 2, Limit: 2, Sort: catalog.ArtistName})
	require.NoError(t, err)
	assert.Equal(t, 1, count.calls(plexSections), "the libraries are listed once")
	assert.Equal(t, source.StatusConnected, conn.ServiceStatus())
}

// TestServerListingsCarryKey covers a listed artist and a listed track having the source key.
//
// The artist has its rating key as its ref, which selects its albums, and no album count. The track
// has its rating key as its ref, its own album with the album's rating key, artist, and year, its
// disc and track numbers, and the codec its encoding names.
func TestServerListingsCarryKey(t *testing.T) {
	t.Parallel()

	server, _, _ := countedServer(t, [2]int{0, 1})
	ctx := t.Context()

	artists, err := server.Artists(ctx, catalog.ArtistQuery{Offset: 0, Limit: 5})
	require.NoError(t, err)
	assert.Equal(t, []catalog.Artist{{Source: plexKey, Ref: "410", Name: "Artist 4-0", Albums: 0}}, artists.Items)

	albums, err := server.Albums(ctx, catalog.AlbumQuery{Artist: artists.Items[0].Ref, Offset: 0, Limit: 5})
	require.NoError(t, err)
	assert.Equal(t, []string{"420"}, refs(albums.Items))

	tracks, err := server.Tracks(ctx, catalog.TrackQuery{Offset: 1, Limit: 5})
	require.NoError(t, err)
	assert.Equal(t, []catalog.Track{{
		Source: plexKey, Ref: "431", Title: "Track 4-0-2", Artist: "Artist 4-0", ArtistRef: "410",
		Album: "Album 4-0", AlbumRef: "420", Format: plexListed, Year: 2004, Disc: 1, Number: 2,
		Duration: time.Minute,
	}}, tracks.Items)
	assert.Equal(t, 2, tracks.Total)
}

// TestServerTrackOrders covers the tracks of a library listed in another order and that order run
// the other way, each library in the order asked, and a value that is not a track order refused.
func TestServerTrackOrders(t *testing.T) {
	t.Parallel()

	server, _, _ := countedServer(t, [2]int{2, 0})
	ctx := t.Context()

	byTitle, err := server.Tracks(ctx, catalog.TrackQuery{Offset: 0, Limit: 10, Sort: catalog.TrackTitle})
	require.NoError(t, err)
	require.Len(t, byTitle.Items, 4)
	assert.True(t, slices.IsSortedFunc(byTitle.Items, func(a, b catalog.Track) int {
		return strings.Compare(a.Title, b.Title)
	}), "A to Z")

	backward, err := server.Tracks(ctx, catalog.TrackQuery{
		Offset: 0, Limit: 10, Sort: catalog.TrackAlbum, Reversed: true,
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"Album 3-1", "Album 3-1", "Album 3-0", "Album 3-0"}, []string{
		backward.Items[0].Album, backward.Items[1].Album, backward.Items[2].Album, backward.Items[3].Album,
	}, "albums Z to A, each album's tracks in their order")
	assert.Less(t, backward.Items[0].Number, backward.Items[1].Number)

	_, err = server.Tracks(ctx, catalog.TrackQuery{Offset: 0, Limit: 10, Sort: catalog.TrackSort(99)})
	require.ErrorIs(t, err, catalog.ErrUnsupportedSort)
	assert.Equal(t, catalog.TrackSorts(), server.Orders().Tracks, "the server offers every track order")
}

// TestServerArtistOrders covers the artists of a library listed by name the other way, and by when
// the server added each, and the album count order refused.
func TestServerArtistOrders(t *testing.T) {
	t.Parallel()

	server, _, _ := countedServer(t, [2]int{3, 0})
	ctx := t.Context()

	backward, err := server.Artists(ctx, catalog.ArtistQuery{Offset: 0, Limit: 10, Sort: catalog.ArtistName, Reversed: true})
	require.NoError(t, err)
	assert.True(t, slices.IsSortedFunc(backward.Items, func(a, b catalog.Artist) int {
		return strings.Compare(b.Name, a.Name)
	}), "Z to A")

	added, err := server.Artists(ctx, catalog.ArtistQuery{Offset: 0, Limit: 10, Sort: catalog.ArtistAdded})
	require.NoError(t, err)
	assert.Len(t, added.Items, len(backward.Items))

	_, err = server.Artists(ctx, catalog.ArtistQuery{Offset: 0, Limit: 10, Sort: catalog.ArtistAlbums})
	require.ErrorIs(t, err, catalog.ErrUnsupportedSort)
	assert.Equal(t, []catalog.ArtistSort{catalog.ArtistName, catalog.ArtistAdded}, server.Orders().Artists)
}

// TestServerDatedTracks covers the tracks of every music library listed with when the server added
// each, across the libraries in the server's order. Each playable track has the time its library
// gives, and the listing counts every library's tracks. A bad page sends nothing.
func TestServerDatedTracks(t *testing.T) {
	t.Parallel()

	server, count, _ := countedServer(t, [2]int{2, 1})

	page, err := server.DatedTracks(t.Context(), catalog.ListQuery{Offset: 0, Limit: 10})
	require.NoError(t, err)
	assert.Equal(t, 6, page.Total)
	require.Len(t, page.Items, 6)

	// want lists the number in its library of the album each track is on.
	want := []int{0, 0, 1, 1, 0, 0}

	for i, album := range want {
		assert.Equal(t, plexKey, page.Items[i].Track.Source)
		assert.NotEmpty(t, page.Items[i].Track.Ref)
		assert.True(t, plextest.AlbumAdded(album).Equal(page.Items[i].Added), "track %d", i)
	}

	sent := count.total()

	_, err = server.DatedTracks(t.Context(), catalog.ListQuery{Offset: -1, Limit: 10})
	require.ErrorIs(t, err, catalog.ErrBadListQuery)
	assert.Equal(t, sent, count.total(), "a refused page sends nothing")

	count.refuse(plexSecond)

	_, err = server.DatedTracks(t.Context(), catalog.ListQuery{Offset: 0, Limit: 10})
	require.ErrorContains(t, err, "list tracks")
}

// TestServerTracksUnplayable covers a track without a file in each of two libraries. The listing leaves
// them out and counts them as skipped, and the total still counts them.
func TestServerTracksUnplayable(t *testing.T) {
	t.Parallel()

	server, count, _ := countedServer(t, [2]int{2, 1})
	next := count.next
	// The first track of each listing comes back without its file.
	count.next = httpxtest.RoundTripFunc(func(req *http.Request) (*http.Response, error) {
		resp, err := next.RoundTrip(req)
		if err != nil {
			return nil, err
		}

		sent := resp.Body

		defer func() { _ = sent.Close() }()

		body, err := io.ReadAll(sent)
		if err != nil {
			return nil, err
		}

		body = bytes.Replace(body, []byte(`"Media":`), []byte(`"Gone":`), 1)
		resp.Body, resp.ContentLength = io.NopCloser(bytes.NewReader(body)), int64(len(body))

		return resp, nil
	})

	page, err := server.Tracks(t.Context(), catalog.TrackQuery{Offset: 0, Limit: 10, Sort: catalog.TrackArtist})
	require.NoError(t, err)
	assert.Len(t, page.Items, 4)
	assert.Equal(t, 2, page.Skipped)
	assert.Equal(t, 6, page.Total)
}

// TestServerListingFailures covers a library that cannot be listed failing the whole page, with an
// error that says what was being listed.
func TestServerListingFailures(t *testing.T) {
	t.Parallel()

	server, count, _ := countedServer(t, [2]int{3, 2})
	count.refuse(plexSecond)

	_, err := server.Artists(t.Context(), catalog.ArtistQuery{Offset: 0, Limit: 5})
	require.ErrorContains(t, err, "list artists")

	_, err = server.Tracks(t.Context(), catalog.TrackQuery{Offset: 0, Limit: 5})
	require.ErrorContains(t, err, "list tracks")
}

// plexArtistRefs asks a server for a page of its artists.
//
// Parameters:
//   - t: the test.
//   - server: the server.
//   - query: the page.
//
// Returns:
//   - []string: the Refs of the artists on the page.
//   - int: the listing's total.
//   - error: the listing's failure.
func plexArtistRefs(t *testing.T, server *server, query catalog.ListQuery) ([]string, int, error) {
	t.Helper()

	page, err := server.Artists(t.Context(), catalog.ArtistQuery{Offset: query.Offset, Limit: query.Limit})

	return artistRefs(page.Items), page.Total, err
}

// plexTrackRefs asks a server for a page of its tracks.
//
// Parameters:
//   - t: the test.
//   - server: the server.
//   - query: the page.
//
// Returns:
//   - []string: the Refs of the tracks on the page.
//   - int: the listing's total.
//   - error: the listing's failure.
func plexTrackRefs(t *testing.T, server *server, query catalog.ListQuery) ([]string, int, error) {
	t.Helper()

	page, err := server.Tracks(t.Context(), catalog.TrackQuery{Offset: query.Offset, Limit: query.Limit})

	return trackRefs(page.Items), page.Total, err
}
