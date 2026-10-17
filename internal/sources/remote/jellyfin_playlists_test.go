// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
)

// jellyfinPlaylistBrowser starts a fake Jellyfin server whose user has two albums and the given
// playlists, and connects to it through a client that counts requests. Playlist jp0 holds album
// 1's tracks, a music video, then album 0's tracks, and has a primary image. Playlist jp1 holds
// nothing and has no image. Every other request goes to the albums.
//
// Parameters:
//   - t: the test.
//   - lists: the playlists, in name order, as the listing sends them.
//
// Returns:
//   - *jellyfinServer: the connected server, keyed [jellyfinKey].
//   - *counter: the requests sent.
func jellyfinPlaylistBrowser(t *testing.T, lists []jellyfin.Item) (*jellyfinServer, *counter) {
	t.Helper()

	catalog := jellyfinCatalog{albums: 2}

	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		authorized := strings.Contains(r.Header.Get("Authorization"), `Token="`+jellyfinToken+`"`) &&
			query.Get("userId") == jellyfinUser

		switch {
		case authorized && r.URL.Path == "/Items" && query.Get("IncludeItemTypes") == "Playlist":
			if query.Get("Fields") != "ChildCount,CumulativeRunTimeTicks" {
				http.Error(w, "missing fields", http.StatusBadRequest)

				return
			}

			catalog.page(w, query, "SortName", slices.Clone(lists))
		case authorized && r.URL.Path == "/Playlists/jp0/Items":
			entries := slices.Concat(asAudio(catalog.trackItems(1)), []jellyfin.Item{{ID: "v1", Name: "Video", Type: "MusicVideo"}},
				asAudio(catalog.trackItems(0)))

			catalog.reply(w, query, entries, len(entries))
		case authorized && r.URL.Path == "/Playlists/jp1/Items":
			catalog.reply(w, query, nil, 0)
		case r.URL.Path == "/Items/jp0/Images/Primary":
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(fakeCover("jp0"))
		default:
			catalog.serve(w, r)
		}
	}))
	t.Cleanup(fake.Close)

	client, count := countingClient()
	acct := accounts.Account{
		Kind: accounts.KindJellyfin, Name: "den", URL: fake.URL, ID: 7,
		Extra: map[string]string{ExtraJellyfinUser: jellyfinUser, ExtraJellyfinDevice: "device-1"},
	}

	server, err := newJellyfinServer(&acct, map[string]secrets.Secret{FieldJellyfinToken: secrets.New(jellyfinToken)},
		client)
	require.NoError(t, err)

	return server, count
}

// asAudio marks items as audio entries, as Jellyfin types tracks.
//
// Parameters:
//   - items: the items, which are changed.
//
// Returns:
//   - []jellyfin.Item: the items.
func asAudio(items []jellyfin.Item) []jellyfin.Item {
	for i := range items {
		items[i].Type = "Audio"
	}

	return items
}

// jellyfinLists returns the playlists [jellyfinPlaylistBrowser] serves in the usual case.
//
// Returns:
//   - []jellyfin.Item: the playlists jp0 and jp1.
func jellyfinLists() []jellyfin.Item {
	return []jellyfin.Item{
		{ID: "jp0", Name: "Night", Type: "Playlist", ChildCount: 5, CumulativeRunTimeTicks: int64(4 * time.Minute / 100)},
		{ID: "jp1", Name: "Quiet", Type: "Playlist"},
	}
}

// TestJellyfinPlaylists covers the playlist pages with the entry count and length the server
// gives, a page past the end, an empty listing, and a page refused before any request.
func TestJellyfinPlaylists(t *testing.T) {
	t.Parallel()

	server, count := jellyfinPlaylistBrowser(t, jellyfinLists())

	page, err := server.Playlists(t.Context(), sources.ListQuery{Offset: 0, Limit: 1})
	require.NoError(t, err)
	assert.Equal(t, sources.Page[sources.Playlist]{Items: []sources.Playlist{{
		Source: jellyfinKey, Ref: "jp0", Title: "Night", Owner: "", Count: 5, Duration: 4 * time.Minute,
	}}, Total: 2}, page)

	page, err = server.Playlists(t.Context(), sources.ListQuery{Offset: 1, Limit: 5})
	require.NoError(t, err)
	assert.Equal(t, []sources.Playlist{{Source: jellyfinKey, Ref: "jp1", Title: "Quiet"}}, page.Items)

	page, err = server.Playlists(t.Context(), sources.ListQuery{Offset: 5, Limit: 5})
	require.NoError(t, err)
	assert.Equal(t, sources.Page[sources.Playlist]{Items: []sources.Playlist{}, Total: 2}, page)

	_, err = server.Playlists(t.Context(), sources.ListQuery{Offset: -1, Limit: 5})
	require.ErrorIs(t, err, sources.ErrBadListQuery)
	assert.Equal(t, 3, count.total())

	empty, _ := jellyfinPlaylistBrowser(t, nil)

	page, err = empty.Playlists(t.Context(), sources.ListQuery{Offset: 0, Limit: 5})
	require.NoError(t, err)
	assert.Equal(t, sources.Page[sources.Playlist]{Items: []sources.Playlist{}, Total: 0}, page)
}

// TestJellyfinPlaylistTracks covers a playlist's audio entries in playlist order, carrying the
// same refs, formats and gain data as the albums' tracks, the music video in it dropped, an
// empty playlist, and a playlist the server does not have.
func TestJellyfinPlaylistTracks(t *testing.T) {
	t.Parallel()

	server, _ := jellyfinPlaylistBrowser(t, jellyfinLists())

	second, err := server.AlbumTracks(t.Context(), jellyfinAlbumID(1))
	require.NoError(t, err)
	first, err := server.AlbumTracks(t.Context(), jellyfinAlbumID(0))
	require.NoError(t, err)

	tracks, err := server.PlaylistTracks(t.Context(), "jp0")
	require.NoError(t, err)
	assert.Equal(t, slices.Concat(second, first), tracks)
	assert.Equal(t, jellyfinFormat, tracks[0].Format)
	assert.Equal(t, jellyfinGain, tracks[0].Gain)
	assert.NotContains(t, trackRefs(tracks), "v1", "the video is dropped")

	tracks, err = server.PlaylistTracks(t.Context(), "jp1")
	require.NoError(t, err)
	assert.Empty(t, tracks)

	_, err = server.PlaylistTracks(t.Context(), "jp9")
	require.ErrorIs(t, err, jellyfin.ErrNotFound)
}

// TestJellyfinPlaylistArt covers a playlist's primary image fetched by its Ref, and a playlist
// without one.
func TestJellyfinPlaylistArt(t *testing.T) {
	t.Parallel()

	server, _ := jellyfinPlaylistBrowser(t, jellyfinLists())

	checkArt(t, server, []artCase{
		{album: "jp0", wantType: "image/jpeg", want: fakeCover("jp0")},
		{album: "jp1", wantErr: sources.ErrNoArt, noArt: true},
	})
}
