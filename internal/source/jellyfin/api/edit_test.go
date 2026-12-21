// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestPlaylistEdits covers the method, path, query, and body of each call that changes a playlist,
// and the ID the server gives a new playlist.
func TestPlaylistEdits(t *testing.T) {
	t.Parallel()

	sent := make(chan string, 1)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		sent <- r.Method + " " + r.URL.RequestURI() + " " + string(body)

		if r.URL.Path == "/Playlists" {
			writeJSON(w, `{"Id":"pl9"}`)

			return
		}

		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)

	client := newClient(t, server, "tok")
	ctx := t.Context()

	id, err := client.CreatePlaylist(ctx, "u1", "Road", []string{"a", "b"})
	require.NoError(t, err)
	assert.Equal(t, "pl9", id)
	assert.Equal(t,
		`POST /Playlists {"Name":"Road","UserId":"u1","MediaType":"Audio","Ids":["a","b"],"IsPublic":false}`, <-sent)

	require.NoError(t, client.RenamePlaylist(ctx, "pl", "Day"))
	assert.Equal(t, `POST /Playlists/pl {"Name":"Day"}`, <-sent)

	require.NoError(t, client.DeletePlaylist(ctx, "pl"))
	assert.Equal(t, "DELETE /Items/pl ", <-sent)

	require.NoError(t, client.AddToPlaylist(ctx, "u1", "pl", []string{"a", "b"}))
	assert.Equal(t, "POST /Playlists/pl/Items?ids=a%2Cb&userId=u1 ", <-sent)

	require.NoError(t, client.RemoveFromPlaylist(ctx, "pl", []string{"a", "b"}))
	assert.Equal(t, "DELETE /Playlists/pl/Items?entryIds=a%2Cb ", <-sent)

	require.NoError(t, client.MovePlaylistEntry(ctx, "pl", "b", 0))
	assert.Equal(t, "POST /Playlists/pl/Items/b/Move/0 ", <-sent)
}

// TestPlaylistEditChunks covers adds and removals of more IDs than fit in one request, which take
// one request for each 100 IDs.
func TestPlaylistEditChunks(t *testing.T) {
	t.Parallel()

	counts := make(chan int, 4)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		counts <- len(strings.Split(query.Get("ids")+query.Get("entryIds"), ","))

		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)

	client := newClient(t, server, "tok")

	many := strings.Split(strings.Repeat("x,", 149)+"x", ",")

	require.NoError(t, client.AddToPlaylist(t.Context(), "u1", "pl", many))
	assert.Equal(t, []int{100, 50}, []int{<-counts, <-counts})

	require.NoError(t, client.RemoveFromPlaylist(t.Context(), "pl", many))
	assert.Equal(t, []int{100, 50}, []int{<-counts, <-counts})
}

// TestPlaylistEditRefusals covers the refusals of a change the user may not make. The server
// answers HTTP 403 for any change and HTTP 401 for a delete. HTTP 401 for any other change still
// refuses the credentials, and a playlist the server does not have is not found.
func TestPlaylistEditRefusals(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/Playlists/gone":
			w.WriteHeader(http.StatusNotFound)
		case "/Playlists/stale", "/Items/theirs":
			w.WriteHeader(http.StatusUnauthorized)
		default:
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	t.Cleanup(server.Close)

	client := newClient(t, server, "tok")
	ctx := t.Context()

	require.ErrorIs(t, client.RenamePlaylist(ctx, "theirs", "Day"), source.ErrNotAllowed)
	require.ErrorIs(t, client.MovePlaylistEntry(ctx, "theirs", "a", 1), source.ErrNotAllowed)
	require.ErrorIs(t, client.DeletePlaylist(ctx, "theirs"), source.ErrNotAllowed)
	require.ErrorIs(t, client.RenamePlaylist(ctx, "stale", "Day"), source.ErrSignIn)
	require.ErrorIs(t, client.RenamePlaylist(ctx, "gone", "Day"), ErrNotFound)

	_, err := client.CreatePlaylist(ctx, "u1", "Road", nil)
	require.ErrorIs(t, err, source.ErrNotAllowed)
}
