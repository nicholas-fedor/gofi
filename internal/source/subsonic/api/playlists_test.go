// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"math"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestPlaylists covers getPlaylists being read whole, with the fields gofi lists and sorts by. It
// also covers an empty list and an answer without the list.
func TestPlaylists(t *testing.T) {
	t.Parallel()

	// tests lists what the server answers and what Playlists makes of it.
	tests := []struct {
		// wantErr is the failure Playlists returns, or nil.
		wantErr error
		// name names the case.
		name string
		// body is the server's answer.
		body string
		// want is the list Playlists returns.
		want []Playlist
	}{
		{
			name: "two playlists",
			body: `{"subsonic-response":{"status":"ok","playlists":{"playlist":[
				{"id":"pl1","name":"Night","owner":"nick","public":true,"songCount":12,"duration":2700,
				 "coverArt":"pl-pl1_65f0","created":"2024-05-01T10:00:00Z","changed":"2024-06-01T10:00:00Z"},
				{"id":"pl2","name":"Shared","owner":"ann"}]}}}`,
			want: []Playlist{
				{
					ID: "pl1", Name: "Night", Owner: "nick", CoverArt: "pl-pl1_65f0", Created: "2024-05-01T10:00:00Z",
					Changed: "2024-06-01T10:00:00Z", SongCount: 12, Duration: 2700,
				},
				{ID: "pl2", Name: "Shared", Owner: "ann", CoverArt: "", Created: "", Changed: "", SongCount: 0, Duration: 0},
			},
		},
		{name: "no playlists", body: `{"subsonic-response":{"status":"ok","playlists":{}}}`, want: nil},
		{name: "no list at all", body: `{"subsonic-response":{"status":"ok"}}`, wantErr: errBadResponse},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := subsonictest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/rest/getPlaylists" {
					http.NotFound(w, r)

					return
				}

				subsonictest.WriteJSON(w, tt.body)
			})

			got, err := newClient(t, server, subsonictest.ServerPassword).Playlists(t.Context())
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestPlaylist covers getPlaylist asking for the playlist by ID and returning its songs in
// playlist order. It also covers a playlist the server does not have and an answer without the
// playlist.
func TestPlaylist(t *testing.T) {
	t.Parallel()

	server := subsonictest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("id") {
		case "pl1":
			subsonictest.WriteJSON(w, `{"subsonic-response":{"status":"ok","playlist":{"id":"pl1","name":"Night",
				"owner":"nick","songCount":2,"duration":400,"entry":[
				{"id":"s2","title":"Roads","album":"Dummy","albumId":"al2","track":11,"discNumber":1,"duration":300},
				{"id":"s1","title":"Angel","album":"Mezzanine","albumId":"al1","track":1,"duration":100}]}}}`)
		case "empty":
			subsonictest.WriteJSON(w, `{"subsonic-response":{"status":"ok"}}`)
		default:
			subsonictest.WriteJSON(w, `{"subsonic-response":{"status":"failed","error":{"code":70,"message":"not found"}}}`)
		}
	})
	client := newClient(t, server, subsonictest.ServerPassword)

	playlist, songs, err := client.Playlist(t.Context(), "pl1")
	require.NoError(t, err)
	assert.Equal(t, Playlist{
		ID: "pl1", Name: "Night", Owner: "nick", CoverArt: "", Created: "", Changed: "", SongCount: 2, Duration: 400,
	},
		playlist)
	assert.Equal(t, 400*time.Second, playlist.Length())
	require.Len(t, songs, 2)
	assert.Equal(t, "s2", songs[0].ID)
	assert.Equal(t, 11, songs[0].Track)
	assert.Equal(t, "s1", songs[1].ID)

	_, _, err = client.Playlist(t.Context(), "gone")
	require.ErrorIs(t, err, ErrNotFound)

	_, _, err = client.Playlist(t.Context(), "empty")
	require.ErrorIs(t, err, errBadResponse)
}

// TestPlaylistLength covers a playlist's length in seconds, and the lengths that read as unknown:
// none, a negative one, and one too long for a duration, which would otherwise wrap.
func TestPlaylistLength(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 400*time.Second, (&Playlist{Duration: 400}).Length())
	assert.Zero(t, (&Playlist{}).Length())
	assert.Zero(t, (&Playlist{Duration: -1}).Length())
	assert.Zero(t, (&Playlist{Duration: math.MaxInt}).Length())
}

// TestPlaylistDates covers when a playlist was created and last changed, as OpenSubsonic sends them
// in ISO 8601, and the dates that read as unknown: none, and one that is not RFC 3339.
func TestPlaylistDates(t *testing.T) {
	t.Parallel()

	created := time.Date(2023, time.March, 16, 3, 18, 41, 0, time.UTC)
	playlist := Playlist{Created: "2023-03-16T03:18:41+00:00", Changed: "2023-03-16T04:18:41+01:00"}

	assert.Equal(t, created, playlist.Added().UTC())
	assert.Equal(t, created, playlist.Updated().UTC())
	assert.Zero(t, (&Playlist{}).Added())
	assert.Zero(t, (&Playlist{Changed: "16 March 2023"}).Updated())
}

// TestPlaylistChanges covers the parameters createPlaylist, updatePlaylist and deletePlaylist send.
// It also covers a createPlaylist answer without the playlist and a refused change.
func TestPlaylistChanges(t *testing.T) {
	t.Parallel()

	queries := make(chan url.Values, 1)

	server := subsonictest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		queries <- query

		switch {
		case query.Get("name") == "Old":
			subsonictest.WriteJSON(w, `{"subsonic-response":{"status":"ok"}}`)
		case r.URL.Path == "/rest/createPlaylist":
			subsonictest.WriteJSON(w, `{"subsonic-response":{"status":"ok","playlist":{"id":"pl9","name":"Road",
				"songCount":2}}}`)
		case query.Get("playlistId") == "theirs" || query.Get("id") == "theirs":
			subsonictest.WriteJSON(w, `{"subsonic-response":{"status":"failed","error":{"code":50,"message":"no"}}}`)
		default:
			subsonictest.WriteJSON(w, `{"subsonic-response":{"status":"ok"}}`)
		}
	})
	client := newClient(t, server, subsonictest.ServerPassword)
	ctx := t.Context()

	created, err := client.CreatePlaylist(ctx, InQuery, "Road", []string{"s2", "s1"})
	require.NoError(t, err)
	assert.Equal(t, "pl9", created.ID)
	assert.Equal(t, 2, created.SongCount)

	sent := <-queries
	assert.Equal(t, "Road", sent.Get("name"))
	assert.Equal(t, []string{"s2", "s1"}, sent["songId"])

	created, err = client.CreatePlaylist(ctx, InQuery, "Old", nil)
	require.NoError(t, err)
	assert.Empty(t, created.ID)

	sent = <-queries
	assert.NotContains(t, sent, "songId")

	err = client.UpdatePlaylist(ctx, InQuery, "pl0", &PlaylistChange{Name: "", Add: []string{"s3", "s1"}, Remove: []int{4, 0}})
	require.NoError(t, err)

	sent = <-queries
	assert.Equal(t, "pl0", sent.Get("playlistId"))
	assert.NotContains(t, sent, "name")
	assert.Equal(t, []string{"s3", "s1"}, sent["songIdToAdd"])
	assert.Equal(t, []string{"4", "0"}, sent["songIndexToRemove"])

	err = client.UpdatePlaylist(ctx, InQuery, "pl0", &PlaylistChange{Name: "Day", Add: nil, Remove: nil})
	require.NoError(t, err)

	sent = <-queries
	assert.Equal(t, "Day", sent.Get("name"))
	assert.NotContains(t, sent, "songIdToAdd")

	err = client.UpdatePlaylist(ctx, InQuery, "theirs", &PlaylistChange{Name: "Day", Add: nil, Remove: nil})
	require.ErrorIs(t, err, source.ErrNotAllowed)
	<-queries

	require.NoError(t, client.DeletePlaylist(ctx, "pl0"))
	assert.Equal(t, "pl0", (<-queries).Get("id"))

	require.ErrorIs(t, client.DeletePlaylist(ctx, "theirs"), source.ErrNotAllowed)
	<-queries
}
