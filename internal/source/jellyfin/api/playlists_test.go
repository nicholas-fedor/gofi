// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"encoding/json"
	"math"
	"net/http"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/jellyfintest"
)

// TestPlaylists covers the playlist listing asking for the user's playlists by name with their
// entry counts and lengths, one page at a time. It also covers an empty listing.
func TestPlaylists(t *testing.T) {
	t.Parallel()

	server := jellyfintest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()

		if r.URL.Path != "/Items" || query.Get("IncludeItemTypes") != "Playlist" || query.Get("Recursive") != "true" ||
			query.Get("userId") != jellyfintest.CatalogUserID || query.Get("SortBy") != "SortName" ||
			query.Get("Fields") != "ChildCount,CumulativeRunTimeTicks" ||
			query.Get("EnableTotalRecordCount") != "true" {
			http.Error(w, "unexpected listing", http.StatusBadRequest)

			return
		}

		if query.Get("StartIndex") != "0" {
			writeJSON(w, `{"Items":[],"TotalRecordCount":2}`)

			return
		}

		writeJSON(w, `{"Items":[{"Id":"p1","Name":"Night","Type":"Playlist","ChildCount":3,
			"CumulativeRunTimeTicks":18000000000}],"TotalRecordCount":2}`)
	})
	client := newClient(t, server, jellyfintest.ServerToken)

	items, total, err := client.Playlists(t.Context(), jellyfintest.CatalogUserID, 0, 1)
	require.NoError(t, err)
	assert.Equal(t, 2, total)
	require.Len(t, items, 1)
	assert.Equal(t, "p1", items[0].ID)
	assert.Equal(t, 3, items[0].ChildCount)
	assert.Equal(t, 30*time.Minute, items[0].PlaylistLength())

	items, total, err = client.Playlists(t.Context(), jellyfintest.CatalogUserID, 5, 1)
	require.NoError(t, err)
	assert.Equal(t, 2, total)
	assert.Empty(t, items)
}

// TestPlaylistTracks covers a playlist's entries being read in pages of 500 until a short page
// ends the listing, whether or not the server counts the entries. The entries come in playlist
// order, and only the audio entries are kept.
func TestPlaylistTracks(t *testing.T) {
	t.Parallel()

	// entries is the playlist: one more entry than a page holds, the second a music video.
	entries := make([]Item, 0, entryPage+1)

	for i := range entryPage + 1 {
		kind := typeAudio
		if i == 1 {
			kind = "MusicVideo"
		}

		entries = append(entries, Item{ID: "e" + strconv.Itoa(i), Type: kind})
	}

	// tests lists whether the server counts the entries in each reply.
	tests := map[string]bool{"counted": true, "not counted": false}

	for name, counted := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var requests atomic.Int32

			server := jellyfintest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)

				query := r.URL.Query()

				if r.URL.Path != "/Playlists/p1/Items" || query.Get("userId") != jellyfintest.CatalogUserID ||
					query.Get("Fields") != trackFields || query.Get("Limit") != strconv.Itoa(entryPage) {
					http.NotFound(w, r)

					return
				}

				start, err := strconv.Atoi(query.Get("StartIndex"))
				if err != nil || start < 0 {
					http.Error(w, "bad start", http.StatusBadRequest)

					return
				}

				reply := map[string]any{"Items": entries[min(start, len(entries)):min(start+entryPage, len(entries))]}
				if counted {
					reply["TotalRecordCount"] = len(entries)
				}

				// Items of strings always encode.
				raw, _ := json.Marshal(reply)

				writeJSON(w, string(raw))
			})
			client := newClient(t, server, jellyfintest.ServerToken)

			tracks, err := client.PlaylistTracks(t.Context(), jellyfintest.CatalogUserID, "p1")
			require.NoError(t, err)
			assert.Equal(t, int32(2), requests.Load())
			require.Len(t, tracks, entryPage)
			assert.Equal(t, []string{"e0", "e2", "e3"}, ids(tracks[:3]))
			assert.Equal(t, "e"+strconv.Itoa(entryPage), tracks[len(tracks)-1].ID)
		})
	}
}

// TestPlaylistTracksRefused covers the refusals. An empty ID sends no request, and a playlist the
// server does not have is not found.
func TestPlaylistTracksRefused(t *testing.T) {
	t.Parallel()

	var requests atomic.Int32

	server := jellyfintest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		http.NotFound(w, r)
	})
	client := newClient(t, server, jellyfintest.ServerToken)

	_, err := client.PlaylistTracks(t.Context(), jellyfintest.CatalogUserID, "")
	require.ErrorIs(t, err, ErrNotFound)
	assert.Equal(t, int32(0), requests.Load())

	_, err = client.PlaylistTracks(t.Context(), jellyfintest.CatalogUserID, "gone")
	require.ErrorIs(t, err, ErrNotFound)
}

// TestItemPlaylistLength covers a playlist's cumulative run time, its own run time when the
// server sends only that, and the run times that read as unknown: a negative one, and one too
// long for a duration, which would otherwise wrap.
func TestItemPlaylistLength(t *testing.T) {
	t.Parallel()

	// tests lists each playlist and the length it gives.
	tests := []struct {
		// name names the case.
		name string
		// item is the playlist.
		item Item
		// want is the length.
		want time.Duration
	}{
		{name: "cumulative", item: Item{CumulativeRunTimeTicks: 18_000_000_000, RunTimeTicks: 1}, want: 30 * time.Minute},
		{name: "own", item: Item{RunTimeTicks: 600_000_000}, want: time.Minute},
		{name: "negative", item: Item{CumulativeRunTimeTicks: -1, RunTimeTicks: 600_000_000}, want: 0},
		{name: "too long", item: Item{CumulativeRunTimeTicks: math.MaxInt64}, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, tt.item.PlaylistLength())
		})
	}
}
