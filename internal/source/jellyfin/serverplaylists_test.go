// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/jellyfintest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// connectedPlaylists starts a fake Jellyfin server whose user has two albums and the given
// playlists, and connects to it through a client that counts requests. Playlist jp0 holds album
// 1's tracks, a music video, then album 0's tracks. It has a primary image. Playlist jp1 holds
// nothing and has no image. Every other request goes to the albums.
//
// Parameters:
//   - t: the test.
//   - lists: the playlists, in name order, as the listing sends them.
//
// Returns:
//   - *server: the connected server, keyed jellyfin:7.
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

			served.Page(w, query, "SortName", slices.Clone(lists))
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
		Extra: map[string]string{ExtraUser: jellyfintest.CatalogUserID, ExtraDevice: "device-1"},
	}

	server, err := newServer(&acct, map[string]secrets.Secret{FieldToken: secrets.New(jellyfintest.CatalogToken)},
		client, streamContainers)
	require.NoError(t, err)

	return server, count
}

// asAudio marks items as audio entries, as Jellyfin types tracks.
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

// TestServerPlaylists covers the playlist pages with the entry count and length the server
// gives. It also covers a page past the end, an empty listing and a page refused before any
// request.
func TestServerPlaylists(t *testing.T) {
	t.Parallel()

	server, count := connectedPlaylists(t, fakeLists())

	page, err := server.Playlists(t.Context(), catalog.ListQuery{Offset: 0, Limit: 1})
	require.NoError(t, err)
	assert.Equal(t, catalog.Page[catalog.Playlist]{Items: []catalog.Playlist{{
		Source: serverKey, Ref: "jp0", Title: "Night", Owner: "", Count: 5, Duration: 4 * time.Minute,
	}}, Total: 2}, page)

	page, err = server.Playlists(t.Context(), catalog.ListQuery{Offset: 1, Limit: 5})
	require.NoError(t, err)
	assert.Equal(t, []catalog.Playlist{{Source: serverKey, Ref: "jp1", Title: "Quiet"}}, page.Items)

	page, err = server.Playlists(t.Context(), catalog.ListQuery{Offset: 5, Limit: 5})
	require.NoError(t, err)
	assert.Equal(t, catalog.Page[catalog.Playlist]{Items: []catalog.Playlist{}, Total: 2}, page)

	_, err = server.Playlists(t.Context(), catalog.ListQuery{Offset: -1, Limit: 5})
	require.ErrorIs(t, err, catalog.ErrBadListQuery)
	assert.Equal(t, 3, count.total())

	empty, _ := connectedPlaylists(t, nil)

	page, err = empty.Playlists(t.Context(), catalog.ListQuery{Offset: 0, Limit: 5})
	require.NoError(t, err)
	assert.Equal(t, catalog.Page[catalog.Playlist]{Items: []catalog.Playlist{}, Total: 0}, page)
}

// TestServerPlaylistTracks covers a playlist's audio entries in playlist order. They carry the
// same refs, formats and gain data as the albums' tracks, and the music video in it is dropped.
// It also covers an empty playlist and a playlist the server does not have.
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
	require.ErrorIs(t, err, ErrNotFound)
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
