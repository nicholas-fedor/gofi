// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/jellyfintest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/jellyfin/api"
)

// TestServerShelves covers the server's listings of its albums' genres, as the server names them,
// and of the decades of their years.
//
// Genres sort by name ignoring case and each is there once. Decades are the newest first, without
// any album that has no year.
func TestServerShelves(t *testing.T) {
	t.Parallel()

	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/Genres":
			_, _ = w.Write([]byte(`{"Items":[{"Id":"g2","Name":"trip hop"},{"Id":"g1","Name":"Ambient"},` +
				`{"Id":"g3","Name":"Ambient"}]}`))
		default:
			_, _ = w.Write([]byte(`{"Years":[1998,0,1991,2007,1995]}`))
		}
	}))
	t.Cleanup(fake.Close)

	acct := accounts.Account{
		Kind: accounts.KindJellyfin, Name: "den", URL: fake.URL, ID: 7,
		Extra: map[string]string{extraUser: "u1", extraDevice: "device-1"},
	}
	server, err := newServer(&acct, map[string]secrets.Secret{fieldToken: secrets.New("token")}, httpx.NewClient(), "")
	require.NoError(t, err)

	shelves := server.Shelves()

	genres, err := shelves.Genres(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []string{"Ambient", "trip hop"}, genres)

	decades, err := shelves.Decades(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []int{2000, 1990}, decades)
}

// TestServerListings covers pages of the album artists and of every track. Each page is one request
// that has the page's offset and limit and enables the listing's total. It also covers the totals
// and the refusals, which send nothing.
func TestServerListings(t *testing.T) {
	t.Parallel()

	// tests lists each page asked of a server that has three albums by two album artists.
	tests := []struct {
		// list asks the server for the page and returns the Refs on it and the listing's total.
		list func(t *testing.T, server *server, query catalog.ListQuery) ([]string, int, error)
		// wantErr is the error the page should fail with, or nil.
		wantErr error
		// name names the case.
		name string
		// path is the API path the page is asked of.
		path string
		// want are the Refs on the page.
		want []string
		// query is the page asked for.
		query catalog.ListQuery
		// total is how many entries the listing holds.
		total int
	}{
		{
			name: "first page of artists", list: listArtists, path: "/Artists/AlbumArtists",
			query: catalog.ListQuery{Offset: 0, Limit: 1}, want: []string{"r0"}, total: 2,
		},
		{
			name: "short last page of artists", list: listArtists, path: "/Artists/AlbumArtists",
			query: catalog.ListQuery{Offset: 1, Limit: 5}, want: []string{"r1"}, total: 2,
		},
		{
			name: "past the artists", list: listArtists, path: "/Artists/AlbumArtists",
			query: catalog.ListQuery{Offset: 4, Limit: 5}, want: []string{}, total: 2,
		},
		{
			name: "page of tracks", list: listTracks, path: "/Items",
			query: catalog.ListQuery{Offset: 1, Limit: 3}, want: []string{"t0-2", "t1-1", "t1-2"}, total: 6,
		},
		{
			name: "short last page of tracks", list: listTracks, path: "/Items",
			query: catalog.ListQuery{Offset: 5, Limit: 3}, want: []string{"t2-2"}, total: 6,
		},
		{
			name: "artists with a negative offset", list: listArtists,
			query: catalog.ListQuery{Offset: -1, Limit: 3}, wantErr: catalog.ErrBadListQuery,
		},
		{
			name: "empty page of tracks", list: listTracks,
			query: catalog.ListQuery{Offset: 0, Limit: 0}, wantErr: catalog.ErrBadListQuery,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count := connected(t, jellyfintest.Catalog{Albums: 3}, jellyfintest.CatalogToken)

			got, total, err := tt.list(t, server, tt.query)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Zero(t, count.total(), "a refused page sends nothing")

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.total, total)
			require.Equal(t, 1, count.total(), "a page is one request")

			sent, err := url.ParseQuery(count.sent(tt.path)[0])
			require.NoError(t, err)
			assert.Equal(t, [2]string{strconv.Itoa(tt.query.Offset), strconv.Itoa(tt.query.Limit)},
				[2]string{sent.Get("StartIndex"), sent.Get("Limit")})
		})
	}
}

// TestServerListingsCarryKey covers a listed artist and a listed track having the source key and
// their details.
//
// The track listing leaves out the streams, so a track's format is the codec of its container,
// without a bitrate. Its normalization gains need no streams, and the track has them.
func TestServerListingsCarryKey(t *testing.T) {
	t.Parallel()

	server, _ := connected(t, jellyfintest.Catalog{Albums: 1}, jellyfintest.CatalogToken)

	artists, err := server.Artists(t.Context(), catalog.ArtistQuery{Offset: 0, Limit: 5})
	require.NoError(t, err)
	assert.Equal(t, []catalog.Artist{{Source: serverKey, Ref: "r0", Name: "Artist 0", Albums: 0}}, artists.Items)

	tracks, err := server.Tracks(t.Context(), catalog.TrackQuery{Offset: 0, Limit: 1})
	require.NoError(t, err)
	assert.Equal(t, []catalog.Track{{
		Source: serverKey, Ref: "t0-1", Title: "Song 0-1", Artist: "Artist 0", Album: "Album 0", Genre: "Trip Hop",
		AlbumRef: "j0", Format: audio.Format{Codec: "FLAC", BitDepth: 0, SampleRate: 0, Bitrate: 0}, Gain: fakeGain,
		Year: 2001, Disc: 1, Number: 1, Duration: time.Minute,
	}}, tracks.Items)
}

// TestServerTrackOrders covers the server offering every track order either way, and refusing a
// value that is not an order before any request.
func TestServerTrackOrders(t *testing.T) {
	t.Parallel()

	server, count := connected(t, jellyfintest.Catalog{Albums: 1}, jellyfintest.CatalogToken)
	assert.Equal(t, catalog.TrackSorts(), server.Orders().Tracks)
	assert.Equal(t, []catalog.ArtistSort{catalog.ArtistName, catalog.ArtistAdded}, server.Orders().Artists)

	artists, err := server.Artists(t.Context(), catalog.ArtistQuery{Offset: 0, Limit: 5, Sort: catalog.ArtistAdded})
	require.NoError(t, err)
	assert.NotEmpty(t, artists.Items, "artists by when the server added them")

	before := count.total()

	_, err = server.Tracks(t.Context(), catalog.TrackQuery{Offset: 0, Limit: 1, Sort: catalog.TrackSort(99)})
	require.ErrorIs(t, err, catalog.ErrUnsupportedSort)
	assert.Equal(t, before, count.total(), "a refused order asks for nothing")

	tracks, err := server.Tracks(t.Context(), catalog.TrackQuery{
		Offset: 0, Limit: 5, Sort: catalog.TrackLength, Reversed: true,
	})
	require.NoError(t, err)
	assert.NotEmpty(t, tracks.Items)
}

// listArtists asks a server for a page of its album artists.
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
func listArtists(t *testing.T, server *server, query catalog.ListQuery) ([]string, int, error) {
	t.Helper()

	page, err := server.Artists(t.Context(), catalog.ArtistQuery{Offset: query.Offset, Limit: query.Limit})

	return artistRefs(page.Items), page.Total, err
}

// listTracks asks a server for a page of its tracks.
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
func listTracks(t *testing.T, server *server, query catalog.ListQuery) ([]string, int, error) {
	t.Helper()

	page, err := server.Tracks(t.Context(), catalog.TrackQuery{Offset: query.Offset, Limit: query.Limit})

	return trackRefs(page.Items), page.Total, err
}

// TestServerDatedTracks covers the user's tracks listed with when the server added each. The
// request lists the date among its fields, the listing counts every track, and a bad page sends nothing.
func TestServerDatedTracks(t *testing.T) {
	t.Parallel()

	server, count := connected(t, jellyfintest.Catalog{Albums: 2}, jellyfintest.CatalogToken)

	page, err := server.DatedTracks(t.Context(), catalog.ListQuery{Offset: 1, Limit: 2})
	require.NoError(t, err)
	assert.Equal(t, 4, page.Total)
	require.Len(t, page.Items, 2)

	assert.Equal(t, "t0-2", page.Items[0].Track.Ref)
	assert.Equal(t, serverKey, page.Items[0].Track.Source)
	assert.True(t, jellyfintest.CatalogTrackAdded(0, 2).Equal(page.Items[0].Added))
	assert.Equal(t, "t1-1", page.Items[1].Track.Ref)
	assert.True(t, jellyfintest.CatalogTrackAdded(1, 1).Equal(page.Items[1].Added))

	sent := count.total()

	_, err = server.DatedTracks(t.Context(), catalog.ListQuery{Offset: 0, Limit: 0})
	require.ErrorIs(t, err, catalog.ErrBadListQuery)
	assert.Equal(t, sent, count.total(), "a refused page sends nothing")

	refused, _ := connected(t, jellyfintest.Catalog{Albums: 2}, "wrong")

	_, err = refused.DatedTracks(t.Context(), catalog.ListQuery{Offset: 0, Limit: 2})
	require.Error(t, err)
}

// TestServerTracksUnplayable covers an item without an ID, which cannot be played. The listing leaves it
// out and counts it as skipped, and the total still counts it.
func TestServerTracksUnplayable(t *testing.T) {
	t.Parallel()

	fake := jellyfintest.NewServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"TotalRecordCount":3,"Items":[
			{"Id":"t1","Type":"Audio"},{"Id":"","Type":"Audio"},{"Id":"t2","Type":"Audio"}]}`))
	})

	server := &server{client: sourceOf(t, fake.URL, fake.Client()).client, userID: jellyfintest.CatalogUserID}

	page, err := server.Tracks(t.Context(), catalog.TrackQuery{Offset: 0, Limit: 3, Sort: catalog.TrackArtist})
	require.NoError(t, err)
	assert.Equal(t, []string{"t1", "t2"}, trackRefs(page.Items))
	assert.Equal(t, 1, page.Skipped)
	assert.Equal(t, 3, page.Total)
}

// connectedPlaylists starts a fake Jellyfin server whose user has two albums and the playlists
// passed in, and connects to it through a client that counts requests.
//
// Playlist jp0 holds album 1's tracks, a music video, then album 0's tracks, and has a primary
// image, and playlist jp1 is empty and has none. Every other request goes to the albums.
//
// The server pages the playlists by name, or the newest first.
//
// Parameters:
//   - t: the test.
//   - lists: the playlists, in name order, made in that order.
//
// Returns:
//   - *server: the connected server, keyed "jellyfin:7".
//   - *counter: the requests sent.
func connectedPlaylists(t *testing.T, lists []jellyfintest.Item) (*server, *counter) {
	t.Helper()

	served := jellyfintest.Catalog{Albums: 2}

	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		authorized := strings.Contains(r.Header.Get("Authorization"), `Token="`+jellyfintest.CatalogToken+`"`) &&
			query.Get("userId") == jellyfintest.CatalogUserID

		switch {
		case authorized && r.URL.Path == "/Items" && query.Get("IncludeItemTypes") == "Playlist":
			if query.Get("Fields") != "ChildCount,CumulativeRunTimeTicks" {
				http.Error(w, "missing fields", http.StatusBadRequest)

				return
			}

			listed := slices.Clone(lists)

			switch {
			case query.Get("SortOrder") == "Descending,Ascending":
				slices.Reverse(listed)
				served.Page(w, query, "DateCreated,SortName", listed)
			default:
				served.Page(w, query, "SortName", listed)
			}
		case authorized && r.URL.Path == "/Playlists/jp0/Items":
			entries := slices.Concat(asAudio(served.TrackItems(1)), []jellyfintest.Item{{ID: "v1", Name: "Video", Type: "MusicVideo"}},
				asAudio(served.TrackItems(0)))

			served.Reply(w, query, entries, len(entries))
		case authorized && r.URL.Path == "/Playlists/jp1/Items":
			served.Reply(w, query, nil, 0)
		case r.URL.Path == "/Items/jp0/Images/Primary":
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(jellyfintest.CatalogCover("jp0"))
		default:
			served.Serve(w, r)
		}
	}))
	t.Cleanup(fake.Close)

	client, count := countingClient()
	acct := accounts.Account{
		Kind: accounts.KindJellyfin, Name: "den", URL: fake.URL, ID: 7,
		Extra: map[string]string{extraUser: jellyfintest.CatalogUserID, extraDevice: "device-1"},
	}

	server, err := newServer(&acct, map[string]secrets.Secret{fieldToken: secrets.New(jellyfintest.CatalogToken)},
		client, api.StreamContainers)
	require.NoError(t, err)

	return server, count
}

// asAudio marks items as audio entries.
//
// Parameters:
//   - items: the items, which are changed.
//
// Returns:
//   - []jellyfintest.Item: the items.
func asAudio(items []jellyfintest.Item) []jellyfintest.Item {
	for i := range items {
		items[i].Type = "Audio"
	}

	return items
}

// fakeLists returns the playlists the fake Jellyfin server lists in the usual case.
//
// Returns:
//   - []jellyfintest.Item: the playlists jp0 and jp1.
func fakeLists() []jellyfintest.Item {
	return []jellyfintest.Item{
		{ID: "jp0", Name: "Night", Type: "Playlist", ChildCount: 5, CumulativeRunTimeTicks: int64(4 * time.Minute / 100)},
		{ID: "jp1", Name: "Quiet", Type: "Playlist"},
	}
}

// TestServerPlaylists covers the playlist pages with the entry count and length the server gives.
// It also covers a page past the end, an empty listing, and a page refused before any request.
func TestServerPlaylists(t *testing.T) {
	t.Parallel()

	server, count := connectedPlaylists(t, fakeLists())

	page, err := server.Playlists(t.Context(), catalog.PlaylistQuery{Offset: 0, Limit: 1, Sort: catalog.PlaylistName})
	require.NoError(t, err)
	assert.Equal(t, catalog.Page[catalog.Playlist]{Items: []catalog.Playlist{{
		Source: serverKey, Ref: "jp0", Title: "Night", Owner: "", Count: 5, Duration: 4 * time.Minute,
	}}, Total: 2}, page)

	page, err = server.Playlists(t.Context(), catalog.PlaylistQuery{Offset: 1, Limit: 5, Sort: catalog.PlaylistName})
	require.NoError(t, err)
	assert.Equal(t, []catalog.Playlist{{Source: serverKey, Ref: "jp1", Title: "Quiet"}}, page.Items)

	page, err = server.Playlists(t.Context(), catalog.PlaylistQuery{Offset: 5, Limit: 5, Sort: catalog.PlaylistName})
	require.NoError(t, err)
	assert.Equal(t, catalog.Page[catalog.Playlist]{Items: []catalog.Playlist{}, Total: 2}, page)

	_, err = server.Playlists(t.Context(), catalog.PlaylistQuery{Offset: -1, Limit: 5, Sort: catalog.PlaylistName})
	require.ErrorIs(t, err, catalog.ErrBadListQuery)
	assert.Equal(t, 3, count.total())

	empty, _ := connectedPlaylists(t, nil)

	page, err = empty.Playlists(t.Context(), catalog.PlaylistQuery{Offset: 0, Limit: 5, Sort: catalog.PlaylistName})
	require.NoError(t, err)
	assert.Equal(t, catalog.Page[catalog.Playlist]{Items: []catalog.Playlist{}, Total: 0}, page)
}

// TestServerPlaylistOrders covers the orders a Jellyfin server's playlists list in:
//   - the newest first and by name, each a page the server sorts.
//   - the most entries first, which gofi sorts itself from every playlist it lists by name in
//     pages, since the server sorts by no entry count.
//
// An order the server's playlists do not list in is refused before any request.
func TestServerPlaylistOrders(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []catalog.PlaylistSort{catalog.PlaylistAdded, catalog.PlaylistName, catalog.PlaylistTracks},
		playlistSorts())

	server, count := connectedPlaylists(t, []jellyfintest.Item{
		{ID: "jp0", Name: "Night", Type: "Playlist", ChildCount: 5},
		{ID: "jp1", Name: "Quiet", Type: "Playlist", ChildCount: 9},
		{ID: "jp2", Name: "Zen", Type: "Playlist", ChildCount: 1},
	})

	// tests lists each order with the refs it lists and the listing it requests.
	tests := []struct {
		// sortBy is the SortBy parameter the listing sends.
		sortBy string
		// sortOrder is the SortOrder parameter the listing sends.
		sortOrder string
		// want are the refs in order.
		want []string
		// order is what the page is asked for in.
		order catalog.PlaylistSort
	}{
		{
			order: catalog.PlaylistAdded, want: []string{"jp1", "jp0"}, sortBy: "DateCreated,SortName",
			sortOrder: "Descending,Ascending",
		},
		{order: catalog.PlaylistName, want: []string{"jp1", "jp2"}, sortBy: "SortName", sortOrder: "Ascending"},
		{order: catalog.PlaylistTracks, want: []string{"jp0", "jp2"}, sortBy: "SortName", sortOrder: "Ascending"},
	}

	for i, tt := range tests {
		page, err := server.Playlists(t.Context(), catalog.PlaylistQuery{Offset: 1, Limit: 2, Sort: tt.order})
		require.NoError(t, err)
		assert.Equal(t, 3, page.Total)

		refs := make([]string, 0, len(page.Items))
		for i := range page.Items {
			refs = append(refs, page.Items[i].Ref)
		}

		assert.Equal(t, tt.want, refs, tt.order.String())

		sent, err := url.ParseQuery(count.sent("/Items")[i])
		require.NoError(t, err)
		assert.Equal(t, tt.sortBy, sent.Get("SortBy"), tt.order.String())
		assert.Equal(t, tt.sortOrder, sent.Get("SortOrder"), tt.order.String())
		assert.True(t, sent.Has("StartIndex"), tt.order.String())
		assert.True(t, sent.Has("Limit"), tt.order.String())
	}

	_, err := server.Playlists(t.Context(), catalog.PlaylistQuery{Offset: 0, Limit: 2, Sort: catalog.PlaylistChanged})
	require.ErrorIs(t, err, catalog.ErrUnsupportedSort)
	assert.Equal(t, len(tests), count.total())
}

// TestServerPlaylistTracks covers a playlist's audio entries in playlist order. They have the same
// refs, formats, and gain data as the albums' tracks, and the music video in it is dropped. It also
// covers an empty playlist and a playlist the server does not have.
func TestServerPlaylistTracks(t *testing.T) {
	t.Parallel()

	server, _ := connectedPlaylists(t, fakeLists())

	second, err := server.AlbumTracks(t.Context(), jellyfintest.CatalogAlbumID(1))
	require.NoError(t, err)
	first, err := server.AlbumTracks(t.Context(), jellyfintest.CatalogAlbumID(0))
	require.NoError(t, err)

	tracks, err := server.PlaylistTracks(t.Context(), "jp0")
	require.NoError(t, err)
	assert.Equal(t, slices.Concat(second, first), tracks)
	assert.Equal(t, fakeFormat, tracks[0].Format)
	assert.Equal(t, fakeGain, tracks[0].Gain)
	assert.NotContains(t, trackRefs(tracks), "v1", "the video is dropped")

	tracks, err = server.PlaylistTracks(t.Context(), "jp1")
	require.NoError(t, err)
	assert.Empty(t, tracks)

	_, err = server.PlaylistTracks(t.Context(), "jp9")
	require.ErrorIs(t, err, api.ErrNotFound)
}

// TestServerPlaylistArt covers a playlist's primary image fetched by its Ref, and a playlist
// without one.
func TestServerPlaylistArt(t *testing.T) {
	t.Parallel()

	server, _ := connectedPlaylists(t, fakeLists())

	checkArt(t, server, []artCase{
		{album: "jp0", wantType: "image/jpeg", want: jellyfintest.CatalogCover("jp0")},
		{album: "jp1", wantErr: source.ErrNoArt, noArt: true},
	})
}
