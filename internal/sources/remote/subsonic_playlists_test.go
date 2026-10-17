// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
)

// subsonicCover is the cover art ID the fake Subsonic server's listing gives its first
// playlist, as Navidrome gives one.
const subsonicCover = "pl-pl0_65f0"

// subsonicPlaylistBrowser starts a fake Subsonic server holding two numbered albums and, unless
// none is set, two playlists, and connects to it through a client that counts requests.
// Playlist pl0, Night by nick, holds album 1's songs, then album 0's, then a song without an ID,
// which cannot be played, and its cover is [subsonicCover]. Playlist pl1, Empty by ann, holds
// nothing and has no cover. Every other request goes to the albums.
//
// Parameters:
//   - t: the test.
//   - none: whether the server holds no playlists.
//
// Returns:
//   - *subsonicServer: the connected server, keyed [subsonicKey].
//   - *counter: the requests sent.
func subsonicPlaylistBrowser(t *testing.T, none bool) (*subsonicServer, *counter) {
	t.Helper()

	catalog := subsonicCatalog{list: nil, albums: 2, total: false, openSubsonic: false}

	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()

		switch {
		case query.Get("apiKey") != testKey:
			catalog.serve(w, r)
		case r.URL.Path == "/rest/getPlaylists" && none:
			subsonicReply(w, "playlists", map[string]any{})
		case r.URL.Path == "/rest/getPlaylists":
			subsonicReply(w, "playlists", map[string]any{"playlist": []subsonic.Playlist{
				{ID: "pl0", Name: "Night", Owner: "nick", CoverArt: subsonicCover, SongCount: 5, Duration: 240},
				{ID: "pl1", Name: "Empty", Owner: "ann"},
			}})
		case r.URL.Path == "/rest/getPlaylist":
			subsonicPlaylist(w, query)
		case r.URL.Path == "/rest/getCoverArt" && query.Get("id") == subsonicCover:
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(fakeCover("pl0"))
		default:
			catalog.serve(w, r)
		}
	}))
	t.Cleanup(fake.Close)

	client, count := countingClient()
	acct := accounts.Account{Kind: accounts.KindSubsonic, Name: "attic", URL: fake.URL, Server: "navidrome", ID: 3}

	server, err := newSubsonicServer(&acct, map[string]secrets.Secret{"apikey": secrets.New(testKey)}, client)
	require.NoError(t, err)

	return server, count
}

// subsonicPlaylist answers getPlaylist for the playlists [subsonicPlaylistBrowser] describes,
// and with error 70 for any other.
//
// Parameters:
//   - w: the response.
//   - query: the request parameters.
func subsonicPlaylist(w http.ResponseWriter, query url.Values) {
	switch query.Get("id") {
	case "pl0":
		songs := slices.Concat(subsonicSongs(1), subsonicSongs(0), []subsonic.Song{{Title: "Gone"}})

		subsonicReply(w, "playlist", map[string]any{"id": "pl0", "name": "Night", "entry": songs})
	case "pl1":
		subsonicReply(w, "playlist", map[string]any{"id": "pl1", "name": "Empty"})
	default:
		subsonicReply(w, "error", map[string]any{"code": 70, "message": "Playlist not found"})
	}
}

// TestSubsonicPlaylists covers the playlist pages cut from the one getPlaylists list, with the
// owner, song count and length the listing gives, a page past the end, an empty list, and a
// page refused before any request.
func TestSubsonicPlaylists(t *testing.T) {
	t.Parallel()

	server, count := subsonicPlaylistBrowser(t, false)

	page, err := server.Playlists(t.Context(), sources.ListQuery{Offset: 0, Limit: 1})
	require.NoError(t, err)
	assert.Equal(t, sources.Page[sources.Playlist]{Items: []sources.Playlist{{
		Source: subsonicKey, Ref: "pl0", Title: "Night", Owner: "nick", Count: 5, Duration: 4 * time.Minute,
	}}, Total: 2}, page)

	page, err = server.Playlists(t.Context(), sources.ListQuery{Offset: 1, Limit: 5})
	require.NoError(t, err)
	assert.Equal(t, []sources.Playlist{{Source: subsonicKey, Ref: "pl1", Title: "Empty", Owner: "ann"}}, page.Items)

	page, err = server.Playlists(t.Context(), sources.ListQuery{Offset: 5, Limit: 5})
	require.NoError(t, err)
	assert.Equal(t, 2, page.Total)
	assert.Empty(t, page.Items)
	assert.Equal(t, 3, count.calls("/rest/getPlaylists"))

	_, err = server.Playlists(t.Context(), sources.ListQuery{Offset: 0, Limit: 0})
	require.ErrorIs(t, err, sources.ErrBadListQuery)
	assert.Equal(t, 3, count.total())

	empty, _ := subsonicPlaylistBrowser(t, true)

	page, err = empty.Playlists(t.Context(), sources.ListQuery{Offset: 0, Limit: 5})
	require.NoError(t, err)
	assert.Equal(t, sources.Page[sources.Playlist]{Items: []sources.Playlist{}, Total: 0}, page)
}

// TestSubsonicPlaylistTracks covers a playlist's songs in playlist order, carrying the same
// refs, formats and gain data as the albums' tracks, the song that cannot be played left out,
// an empty playlist, and a playlist the server does not have.
func TestSubsonicPlaylistTracks(t *testing.T) {
	t.Parallel()

	server, _ := subsonicPlaylistBrowser(t, false)

	second, err := server.AlbumTracks(t.Context(), subsonicAlbumID(1))
	require.NoError(t, err)
	first, err := server.AlbumTracks(t.Context(), subsonicAlbumID(0))
	require.NoError(t, err)

	tracks, err := server.PlaylistTracks(t.Context(), "pl0")
	require.NoError(t, err)
	assert.Equal(t, slices.Concat(second, first), tracks)
	assert.Equal(t, subsonicFormat, tracks[0].Format)
	assert.Equal(t, subsonicGain, tracks[0].Gain)

	tracks, err = server.PlaylistTracks(t.Context(), "pl1")
	require.NoError(t, err)
	assert.Empty(t, tracks)

	_, err = server.PlaylistTracks(t.Context(), "gone")
	require.ErrorIs(t, err, subsonic.ErrNotFound)
}

// TestSubsonicPlaylistArt covers a playlist's cover: asked for by the playlist ID before a
// listing, as Navidrome takes it, and by the cover art ID the listing gave afterwards, while an
// album's cover and a playlist without one are unchanged.
func TestSubsonicPlaylistArt(t *testing.T) {
	t.Parallel()

	server, count := subsonicPlaylistBrowser(t, false)

	checkArt(t, server, []artCase{{album: "pl0", wantErr: sources.ErrNoArt, noArt: true}})
	assert.Equal(t, "pl0", sentID(t, count.sent("/rest/getCoverArt")[0]))

	_, err := server.Playlists(t.Context(), sources.ListQuery{Offset: 0, Limit: 5})
	require.NoError(t, err)

	checkArt(t, server, []artCase{
		{album: "pl0", wantType: "image/png", want: fakeCover("pl0")},
		{album: "pl1", wantErr: sources.ErrNoArt, noArt: true},
		{album: subsonicAlbumID(1), wantType: "image/png", want: fakeCover(subsonicAlbumID(1))},
	})
	assert.Equal(t, []string{"pl0", subsonicCover, "pl1", subsonicAlbumID(1)},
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

// TestSubsonicPlaylistCovers covers which listed cover art IDs are kept: only the ones that
// differ from the playlist's own ID.
func TestSubsonicPlaylistCovers(t *testing.T) {
	t.Parallel()

	server, _ := subsonicPlaylistBrowser(t, true)

	server.keepCovers([]subsonic.Playlist{
		{ID: "a", CoverArt: "pl-a_1"}, {ID: "b", CoverArt: "b"}, {ID: "c", CoverArt: ""},
	})

	for ref, want := range map[string]string{"a": "pl-a_1", "b": "b", "c": "c", "al1": "al1"} {
		assert.Equal(t, want, server.coverID(ref), ref)
	}

	assert.Equal(t, map[string]string{"a": "pl-a_1"}, server.covers)
}
