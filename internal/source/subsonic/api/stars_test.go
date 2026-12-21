// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestStarCalls covers the parameters star and unstar send. Each song goes as an id, each album as
// an albumId, and each artist as an artistId, with none of a kind the refs leave empty. It also
// covers a refused call.
func TestStarCalls(t *testing.T) {
	t.Parallel()

	paths := make(chan string, 1)
	queries := make(chan url.Values, 1)

	server := subsonictest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
		paths <- r.URL.Path
		queries <- r.URL.Query()

		if r.URL.Query().Get("id") == "gone" {
			subsonictest.WriteJSON(w, `{"subsonic-response":{"status":"failed","error":{"code":70,"message":"no"}}}`)

			return
		}

		subsonictest.WriteJSON(w, `{"subsonic-response":{"status":"ok"}}`)
	})
	client := newClient(t, server, subsonictest.ServerPassword)
	ctx := t.Context()

	err := client.Star(ctx, InQuery, &source.StarRefs{Tracks: []string{"s1", "s2"}, Albums: []string{"al1"}, Artists: nil})
	require.NoError(t, err)
	assert.Equal(t, "/rest/star", <-paths)

	sent := <-queries
	assert.Equal(t, []string{"s1", "s2"}, sent["id"])
	assert.Equal(t, []string{"al1"}, sent["albumId"])
	assert.NotContains(t, sent, "artistId")

	err = client.Unstar(ctx, InQuery, &source.StarRefs{Tracks: nil, Albums: nil, Artists: []string{"ar1"}})
	require.NoError(t, err)
	assert.Equal(t, "/rest/unstar", <-paths)

	sent = <-queries
	assert.Equal(t, []string{"ar1"}, sent["artistId"])
	assert.NotContains(t, sent, "id")

	err = client.Star(ctx, InQuery, &source.StarRefs{Tracks: []string{"gone"}, Albums: nil, Artists: nil})
	require.Error(t, err)
	<-paths
	<-queries
}

// TestStarred covers the songs, albums, and artists of getStarred2 with when each was starred, a
// date that does not parse, and an answer without the list.
func TestStarred(t *testing.T) {
	t.Parallel()

	answers := map[string]string{
		"full": `{"subsonic-response":{"status":"ok","starred2":{
			"artist":[{"id":"ar1","name":"Massive Attack","albumCount":5,"starred":"2026-12-01T10:00:00Z"}],
			"album":[{"id":"al1","name":"Mezzanine","artist":"Massive Attack","starred":"2026-12-02T10:00:00Z"}],
			"song":[{"id":"s1","title":"Angel","starred":"someday"}]}}}`,
		"none": `{"subsonic-response":{"status":"ok"}}`,
	}

	for _, name := range []string{"full", "none"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server := subsonictest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "/rest/getStarred2", r.URL.Path)
				subsonictest.WriteJSON(w, answers[name])
			})

			starred, err := newClient(t, server, subsonictest.ServerPassword).Starred(t.Context())
			if name == "none" {
				require.ErrorIs(t, err, errBadResponse)

				return
			}

			require.NoError(t, err)
			require.Len(t, starred.Artist, 1)
			require.Len(t, starred.Album, 1)
			require.Len(t, starred.Song, 1)
			assert.Equal(t, time.Date(2026, time.December, 1, 10, 0, 0, 0, time.UTC), starred.Artist[0].StarredAt().UTC())
			assert.Equal(t, time.Date(2026, time.December, 2, 10, 0, 0, 0, time.UTC), starred.Album[0].StarredAt().UTC())
			assert.Zero(t, starred.Song[0].StarredAt(), "a date that does not parse")
		})
	}
}
