// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package pms

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// editingServer returns a server client for a server that replies to every request with one playlist,
// 778, and the method and URL of each request, in order.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *MediaServer: the client.
//   - <-chan string: each request's method and URL, unescaped.
func editingServer(t *testing.T) (*MediaServer, <-chan string) {
	t.Helper()

	asked := make(chan string, 4)

	editing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		target, err := url.QueryUnescape(r.URL.RequestURI())
		assert.NoError(t, err)

		asked <- r.Method + " " + target

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"MediaContainer":{"size":1,"Metadata":[{"ratingKey":"778","type":"playlist",
			"title":"Road","smart":false}]}}`))
	}))
	t.Cleanup(editing.Close)

	server, err := NewMediaServer(httpx.NewClient(), editing.URL, testClient, secrets.New(testServerToken))
	require.NoError(t, err)

	return server, asked
}

// TestPlaylistEdits covers the method and URL of each call that changes a playlist, and the
// playlist a new one and a read answer with.
func TestPlaylistEdits(t *testing.T) {
	t.Parallel()

	server, asked := editingServer(t)
	ctx := t.Context()
	uri := "server://" + testMachine + "/com.plexapp.plugins.library/library/metadata/"

	created, err := server.CreatePlaylist(ctx, testMachine, "Road", []string{"11", "12"})
	require.NoError(t, err)
	assert.Equal(t, "778", string(created.RatingKey))
	assert.Equal(t, "POST /playlists?smart=0&title=Road&type=audio&uri="+uri+"11,12", <-asked)

	_, err = server.CreatePlaylist(ctx, testMachine, "Empty", nil)
	require.NoError(t, err)
	assert.Equal(t, "POST /playlists?smart=0&title=Empty&type=audio", <-asked)

	list, err := server.Playlist(ctx, "778")
	require.NoError(t, err)
	assert.Equal(t, "Road", list.Title)
	assert.Equal(t, "GET /playlists/778", <-asked)

	require.NoError(t, server.RenamePlaylist(ctx, "778", "Day"))
	assert.Equal(t, "PUT /playlists/778?title.locked=1&title.value=Day", <-asked)

	require.NoError(t, server.DeletePlaylist(ctx, "778"))
	assert.Equal(t, "DELETE /playlists/778", <-asked)

	require.NoError(t, server.AddToPlaylist(ctx, testMachine, "778", []string{"13"}))
	assert.Equal(t, "PUT /playlists/778/items?uri="+uri+"13", <-asked)

	require.NoError(t, server.RemoveFromPlaylist(ctx, "778", "101"))
	assert.Equal(t, "DELETE /playlists/778/items/101", <-asked)

	require.NoError(t, server.MovePlaylistEntry(ctx, "778", "101", "103"))
	assert.Equal(t, "PUT /playlists/778/items/101/move?after=103", <-asked)

	require.NoError(t, server.MovePlaylistEntry(ctx, "778", "101", ""))
	assert.Equal(t, "PUT /playlists/778/items/101/move", <-asked)
}

// TestAddToPlaylistChunks covers an add of more tracks than one URI names, which takes one request
// for each 100 tracks.
func TestAddToPlaylistChunks(t *testing.T) {
	t.Parallel()

	server, asked := editingServer(t)

	keys := make([]string, 0, 150)
	for i := range 150 {
		keys = append(keys, strconv.Itoa(1000+i))
	}

	require.NoError(t, server.AddToPlaylist(t.Context(), testMachine, "778", keys))

	for _, want := range []int{100, 50} {
		got := <-asked
		_, named, _ := strings.Cut(got, "/library/metadata/")
		assert.Len(t, strings.Split(named, ","), want)
	}
}

// TestPlaylistEditKeys covers keys that are not rating keys, refused before any request.
func TestPlaylistEditKeys(t *testing.T) {
	t.Parallel()

	server := refusingServer(t)
	ctx := t.Context()

	_, err := server.Playlist(ctx, "a/b")
	require.ErrorIs(t, err, errBadKey)

	_, err = server.CreatePlaylist(ctx, testMachine, "Road", []string{"11", "x"})
	require.ErrorIs(t, err, errBadKey)

	require.ErrorIs(t, server.RenamePlaylist(ctx, "", "Day"), errBadKey)
	require.ErrorIs(t, server.DeletePlaylist(ctx, "../1"), errBadKey)
	require.ErrorIs(t, server.AddToPlaylist(ctx, testMachine, "778", []string{"1,2"}), errBadKey)
	require.ErrorIs(t, server.RemoveFromPlaylist(ctx, "778", "x"), errBadKey)
	require.ErrorIs(t, server.MovePlaylistEntry(ctx, "778", "101", "x"), errBadKey)
}
