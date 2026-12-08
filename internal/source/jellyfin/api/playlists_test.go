// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/jellyfintest"
	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// TestPlaylists covers the playlist listing asking for the user's playlists in the order the server
// sorts them in, with their entry counts and lengths, one page at a time:
//   - the newest first, by DateCreated, and by SortName among those of one date.
//   - by SortName.
//
// It also covers an empty page, and the refusal of an order the server does not sort in, which
// sends no request.
func TestPlaylists(t *testing.T) {
	t.Parallel()

	// tests lists each order with the SortBy and SortOrder it asks for.
	tests := []struct {
		// name names the case.
		name string
		// sortBy is the SortBy parameter.
		sortBy string
		// sortOrder is the SortOrder parameter.
		sortOrder string
		// order is the order.
		order catalog.PlaylistSort
	}{
		{name: "added", order: catalog.PlaylistAdded, sortBy: "DateCreated,SortName", sortOrder: "Descending,Ascending"},
		{name: "name", order: catalog.PlaylistName, sortBy: "SortName", sortOrder: "Ascending"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := jellyfintest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
				query := r.URL.Query()

				if r.URL.Path != "/Items" || query.Get("IncludeItemTypes") != "Playlist" ||
					query.Get("Recursive") != "true" || query.Get("userId") != jellyfintest.CatalogUserID ||
					query.Get("SortBy") != tt.sortBy || query.Get("SortOrder") != tt.sortOrder ||
					query.Get("Fields") != "ChildCount,CumulativeRunTimeTicks" ||
					query.Get("EnableTotalRecordCount") != "true" || query.Get("Limit") != "1" {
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

			items, total, err := client.Playlists(t.Context(), jellyfintest.CatalogUserID, &catalog.PlaylistQuery{Offset: 0, Limit: 1, Sort: tt.order})
			require.NoError(t, err)
			assert.Equal(t, 2, total)
			require.Len(t, items, 1)
			assert.Equal(t, "p1", items[0].ID)
			assert.Equal(t, 3, items[0].ChildCount)
			assert.Equal(t, 30*time.Minute, items[0].PlaylistLength())

			items, total, err = client.Playlists(t.Context(), jellyfintest.CatalogUserID, &catalog.PlaylistQuery{Offset: 5, Limit: 1, Sort: tt.order})
			require.NoError(t, err)
			assert.Equal(t, 2, total)
			assert.Empty(t, items)
		})
	}

	var requests atomic.Int32

	server := jellyfintest.NewServer(t, func(http.ResponseWriter, *http.Request) { requests.Add(1) })

	_, _, err := newClient(t, server, jellyfintest.ServerToken).Playlists(
		t.Context(), jellyfintest.CatalogUserID, &catalog.PlaylistQuery{Offset: 0, Limit: 1, Sort: catalog.PlaylistTracks},
	)
	require.ErrorIs(t, err, catalog.ErrUnsupportedSort)
	assert.Zero(t, requests.Load(), "the refusal sends no request")
}

// TestAllPlaylists covers the listing of every playlist of the user, read by name in pages of 500
// until the total, with their entry counts and lengths. One playlist more than a page holds takes
// two requests.
func TestAllPlaylists(t *testing.T) {
	t.Parallel()

	lists := make([]Item, 0, itemPage+1)
	for i := range itemPage + 1 {
		lists = append(lists, Item{ID: fmt.Sprintf("p%04d", i), Name: "Playlist", Type: typePlaylist, ChildCount: i})
	}

	var requests atomic.Int32

	server := jellyfintest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)

		query := r.URL.Query()
		start, err := strconv.Atoi(query.Get("StartIndex"))

		if err != nil || r.URL.Path != "/Items" || query.Get("IncludeItemTypes") != "Playlist" ||
			query.Get("Recursive") != "true" || query.Get("userId") != jellyfintest.CatalogUserID ||
			query.Get("Fields") != "ChildCount,CumulativeRunTimeTicks" || query.Get("SortBy") != "SortName" ||
			query.Get("Limit") != strconv.Itoa(itemPage) || query.Get("EnableTotalRecordCount") != "true" {
			http.Error(w, "unexpected listing", http.StatusBadRequest)

			return
		}

		// Items of strings and numbers always encode.
		raw, _ := json.Marshal(map[string]any{
			"Items": lists[min(start, len(lists)):min(start+itemPage, len(lists))], "TotalRecordCount": len(lists),
		})

		writeJSON(w, string(raw))
	})

	items, err := newClient(t, server, jellyfintest.ServerToken).AllPlaylists(t.Context(), jellyfintest.CatalogUserID)
	require.NoError(t, err)
	assert.Equal(t, int32(2), requests.Load())
	require.Len(t, items, itemPage+1)
	assert.Equal(t, "p0000", items[0].ID)
	assert.Equal(t, itemPage, items[itemPage].ChildCount)
}

// TestPlaylistTracks covers a playlist's entries being read in pages of 500 until a short page
// ends the listing, whether the server counts the entries or not. The entries come in playlist
// order, and the ones that are not audio are dropped.
func TestPlaylistTracks(t *testing.T) {
	t.Parallel()

	// entries is the playlist: one more entry than a page holds, the second a music video.
	entries := make([]Item, 0, itemPage+1)

	for i := range itemPage + 1 {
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
					query.Get("Fields") != trackFields || query.Get("Limit") != strconv.Itoa(itemPage) {
					http.NotFound(w, r)

					return
				}

				start, err := strconv.Atoi(query.Get("StartIndex"))
				if err != nil || start < 0 {
					http.Error(w, "bad start", http.StatusBadRequest)

					return
				}

				reply := map[string]any{"Items": entries[min(start, len(entries)):min(start+itemPage, len(entries))]}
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
			require.Len(t, tracks, itemPage)
			assert.Equal(t, []string{"e0", "e2", "e3"}, ids(tracks[:3]))
			assert.Equal(t, "e"+strconv.Itoa(itemPage), tracks[len(tracks)-1].ID)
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
