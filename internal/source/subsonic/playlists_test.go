// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic/api"
)

// playlistCover is the cover art ID the fake Subsonic server's listing gives its first
// playlist, as Navidrome gives one.
const playlistCover = "pl-pl0_65f0"

// connectedPlaylists starts a fake Subsonic server with two numbered albums and two
// playlists, or no playlists when none is set. It connects to the server through a client that
// counts requests. Playlist pl0 is Night by nick. It has album 1's songs, then album 0's, then
// a song without an ID, which cannot be played. Its cover is pl-pl0_65f0. Playlist pl1 is Empty
// by ann. It is empty and has no cover. Empty was created after Night, and Night changed
// last. Every other request goes to the albums.
//
// Parameters:
//   - t: the test.
//   - none: whether the server has no playlists.
//
// Returns:
//   - *server: the connected server, keyed subsonic:3.
//   - *counter: the requests sent.
func connectedPlaylists(t *testing.T, none bool) (*server, *counter) {
	t.Helper()

	served := subsonictest.Catalog{List: nil, Albums: 2, Total: false, OpenSubsonic: false}

	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()

		switch {
		case query.Get("apiKey") != subsonictest.CatalogKey:
			served.Serve(w, r)
		case r.URL.Path == "/rest/getPlaylists" && none:
			subsonictest.WriteReply(w, "playlists", map[string]any{})
		case r.URL.Path == "/rest/getPlaylists":
			subsonictest.WriteReply(w, "playlists", map[string]any{"playlist": []api.Playlist{
				{
					ID: "pl0", Name: "Night", Owner: "nick", CoverArt: playlistCover, Created: "2026-01-02T10:00:00Z",
					Changed: "2026-03-01T10:00:00Z", SongCount: 5, Duration: 240,
				},
				{ID: "pl1", Name: "Empty", Owner: "ann", Created: "2026-02-01T10:00:00Z", Changed: "2026-02-02T10:00:00Z"},
			}})
		case r.URL.Path == "/rest/getPlaylist":
			servePlaylist(w, query)
		case r.URL.Path == "/rest/getCoverArt" && query.Get("id") == playlistCover:
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(subsonictest.CatalogCover("pl0"))
		default:
			served.Serve(w, r)
		}
	}))
	t.Cleanup(fake.Close)

	client, count := countingClient()
	acct := accounts.Account{Kind: accounts.KindSubsonic, Name: "attic", URL: fake.URL, Server: "navidrome", ID: 3}

	server, err := newServer(&acct, map[string]secrets.Secret{"apikey": secrets.New(subsonictest.CatalogKey)}, client)
	require.NoError(t, err)

	return server, count
}

// servePlaylist answers getPlaylist for the test server's playlists pl0 and pl1, and with error
// 70 for any other.
//
// Parameters:
//   - w: the response.
//   - query: the request parameters.
func servePlaylist(w http.ResponseWriter, query url.Values) {
	switch query.Get("id") {
	case "pl0":
		songs := slices.Concat(subsonictest.CatalogSongs(1), subsonictest.CatalogSongs(0), []subsonictest.Song{{Title: "Gone"}})

		subsonictest.WriteReply(w, "playlist", map[string]any{"id": "pl0", "name": "Night", "entry": songs})
	case "pl1":
		subsonictest.WriteReply(w, "playlist", map[string]any{"id": "pl1", "name": "Empty"})
	default:
		subsonictest.WriteReply(w, "error", map[string]any{"code": 70, "message": "Playlist not found"})
	}
}

// TestServerPlaylists covers the playlist pages cut from the one getPlaylists list, with the
// owner, song count and length the listing gives. It also covers a page past the end, an empty
// list and a page refused before any request.
func TestServerPlaylists(t *testing.T) {
	t.Parallel()

	server, count := connectedPlaylists(t, false)

	page, err := server.Playlists(t.Context(), catalog.PlaylistQuery{Offset: 0, Limit: 1, Sort: catalog.PlaylistTracks})
	require.NoError(t, err)
	assert.Equal(t, catalog.Page[catalog.Playlist]{Items: []catalog.Playlist{{
		Source: serverKey, Ref: "pl0", Title: "Night", Owner: "nick", Count: 5, Duration: 4 * time.Minute,
	}}, Total: 2}, page)

	page, err = server.Playlists(t.Context(), catalog.PlaylistQuery{Offset: 1, Limit: 5, Sort: catalog.PlaylistTracks})
	require.NoError(t, err)
	assert.Equal(t, []catalog.Playlist{{Source: serverKey, Ref: "pl1", Title: "Empty", Owner: "ann"}}, page.Items)

	page, err = server.Playlists(t.Context(), catalog.PlaylistQuery{Offset: 5, Limit: 5, Sort: catalog.PlaylistTracks})
	require.NoError(t, err)
	assert.Equal(t, 2, page.Total)
	assert.Empty(t, page.Items)
	assert.Equal(t, 3, count.calls("/rest/getPlaylists"))

	_, err = server.Playlists(t.Context(), catalog.PlaylistQuery{Offset: 0, Limit: 0, Sort: catalog.PlaylistTracks})
	require.ErrorIs(t, err, catalog.ErrBadListQuery)
	assert.Equal(t, 3, count.total())

	empty, _ := connectedPlaylists(t, true)

	page, err = empty.Playlists(t.Context(), catalog.PlaylistQuery{Offset: 0, Limit: 5, Sort: catalog.PlaylistTracks})
	require.NoError(t, err)
	assert.Equal(t, catalog.Page[catalog.Playlist]{Items: []catalog.Playlist{}, Total: 0}, page)
}

// TestPlaylistReadOnly covers which listed playlists the user may not change:
//   - one the server marks read-only, as an OpenSubsonic server does for a smart playlist.
//   - one another user owns, since only a playlist's owner may change it on a Subsonic server.
//   - for a source that signs in with an API key, and so knows no user name, only the server's
//     mark counts.
func TestPlaylistReadOnly(t *testing.T) {
	t.Parallel()

	// tests lists each case: the user the source signs in as, the playlist and whether it is
	// read-only.
	tests := []struct {
		// name names the case.
		name string
		// user is the source's user name, or "" for an API key.
		user string
		// list is the playlist as the server describes it.
		list api.Playlist
		// want is whether the playlist is read-only.
		want bool
	}{
		{name: "own", user: "nick", list: api.Playlist{ID: "pl0", Owner: "nick"}, want: false},
		{name: "marked", user: "nick", list: api.Playlist{ID: "pl0", Owner: "nick", Readonly: true}, want: true},
		{name: "another user's", user: "nick", list: api.Playlist{ID: "pl0", Owner: "ann"}, want: true},
		{name: "no owner given", user: "nick", list: api.Playlist{ID: "pl0"}, want: false},
		{name: "API key", user: "", list: api.Playlist{ID: "pl0", Owner: "ann"}, want: false},
		{name: "API key and marked", user: "", list: api.Playlist{ID: "pl0", Owner: "ann", Readonly: true}, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := &server{key: serverKey, user: tt.user}

			listed := server.playlist(&tt.list)
			assert.Equal(t, tt.want, listed.ReadOnly)
			assert.False(t, listed.Smart, "a Subsonic server does not say which playlists are smart")
		})
	}
}

// TestServerPlaylistOrders covers the orders a Subsonic server's playlists list in, which gofi
// sorts from the one getPlaylists list: the newest first, by name, the latest change first and the
// most songs first. The server's own order is refused before any request.
func TestServerPlaylistOrders(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []catalog.PlaylistSort{
		catalog.PlaylistAdded, catalog.PlaylistName, catalog.PlaylistChanged, catalog.PlaylistTracks,
	}, playlistSorts())

	server, count := connectedPlaylists(t, false)

	// tests lists each order with the refs it lists.
	tests := []struct {
		// want are the refs in order.
		want []string
		// order is the order.
		order catalog.PlaylistSort
	}{
		{order: catalog.PlaylistAdded, want: []string{"pl1", "pl0"}},
		{order: catalog.PlaylistName, want: []string{"pl1", "pl0"}},
		{order: catalog.PlaylistChanged, want: []string{"pl0", "pl1"}},
		{order: catalog.PlaylistTracks, want: []string{"pl0", "pl1"}},
	}

	for _, tt := range tests {
		page, err := server.Playlists(t.Context(), catalog.PlaylistQuery{Offset: 0, Limit: 5, Sort: tt.order})
		require.NoError(t, err)

		refs := make([]string, 0, len(page.Items))
		for i := range page.Items {
			refs = append(refs, page.Items[i].Ref)
		}

		assert.Equal(t, tt.want, refs, tt.order.String())
	}

	_, err := server.Playlists(t.Context(), catalog.PlaylistQuery{Offset: 0, Limit: 5, Sort: catalog.PlaylistSourceOrder})
	require.ErrorIs(t, err, catalog.ErrUnsupportedSort)
	assert.Equal(t, len(tests), count.total())
}

// TestServerPlaylistTracks covers a playlist's songs in playlist order. They have the same
// refs, formats and gain data as the albums' tracks, and the song that cannot be played is left
// out. It also covers an empty playlist and a playlist the server does not have.
func TestServerPlaylistTracks(t *testing.T) {
	t.Parallel()

	server, _ := connectedPlaylists(t, false)

	second, err := server.AlbumTracks(t.Context(), subsonictest.CatalogAlbumID(1))
	require.NoError(t, err)
	first, err := server.AlbumTracks(t.Context(), subsonictest.CatalogAlbumID(0))
	require.NoError(t, err)

	tracks, err := server.PlaylistTracks(t.Context(), "pl0")
	require.NoError(t, err)
	assert.Equal(t, slices.Concat(second, first), tracks)
	assert.Equal(t, fakeFormat, tracks[0].Format)
	assert.Equal(t, fakeGain, tracks[0].Gain)

	tracks, err = server.PlaylistTracks(t.Context(), "pl1")
	require.NoError(t, err)
	assert.Empty(t, tracks)

	_, err = server.PlaylistTracks(t.Context(), "gone")
	require.ErrorIs(t, err, api.ErrNotFound)
}

// TestServerPlaylistArt covers a playlist's cover. Before a listing, it is asked for by the
// playlist ID, as Navidrome takes it. Afterwards it is asked for by the cover art ID the
// listing gave. An album's cover and a playlist without one are unchanged.
func TestServerPlaylistArt(t *testing.T) {
	t.Parallel()

	server, count := connectedPlaylists(t, false)

	checkArt(t, server, []artCase{{album: "pl0", wantErr: source.ErrNoArt, noArt: true}})
	assert.Equal(t, "pl0", sentID(t, count.sent("/rest/getCoverArt")[0]))

	_, err := server.Playlists(t.Context(), catalog.PlaylistQuery{Offset: 0, Limit: 5, Sort: catalog.PlaylistTracks})
	require.NoError(t, err)

	checkArt(t, server, []artCase{
		{album: "pl0", wantType: "image/png", want: subsonictest.CatalogCover("pl0")},
		{album: "pl1", wantErr: source.ErrNoArt, noArt: true},
		{album: subsonictest.CatalogAlbumID(1), wantType: "image/png", want: subsonictest.CatalogCover(subsonictest.CatalogAlbumID(1))},
	})
	assert.Equal(t, []string{"pl0", playlistCover, "pl1", subsonictest.CatalogAlbumID(1)},
		sentIDs(t, count.sent("/rest/getCoverArt")))
}

// sentID returns the id parameter of a request's query string.
//
// Parameters:
//   - t: the test.
//   - query: the query string.
//
// Returns:
//   - string: the id.
func sentID(t *testing.T, query string) string {
	t.Helper()

	values, err := url.ParseQuery(query)
	require.NoError(t, err)

	return values.Get("id")
}

// sentIDs returns the id parameter of each request's query string, in order.
//
// Parameters:
//   - t: the test.
//   - queries: the query strings.
//
// Returns:
//   - []string: the ids.
func sentIDs(t *testing.T, queries []string) []string {
	t.Helper()

	ids := make([]string, 0, len(queries))

	for _, query := range queries {
		ids = append(ids, sentID(t, query))
	}

	return ids
}

// TestServerPlaylistCovers covers which listed cover art IDs are kept: only the ones that
// differ from the playlist's own ID.
func TestServerPlaylistCovers(t *testing.T) {
	t.Parallel()

	server, _ := connectedPlaylists(t, true)

	server.keepCovers([]api.Playlist{
		{ID: "a", CoverArt: "pl-a_1"}, {ID: "b", CoverArt: "b"}, {ID: "c", CoverArt: ""},
	})

	for ref, want := range map[string]string{"a": "pl-a_1", "b": "b", "c": "c", "al1": "al1"} {
		assert.Equal(t, want, server.coverID(ref), ref)
	}

	assert.Equal(t, map[string]string{"a": "pl-a_1"}, server.covers)
}
