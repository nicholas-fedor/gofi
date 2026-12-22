// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package pms

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/plextest"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// TestPlaylists covers a page of the server's audio playlists with their total, each with the
// fields gofi lists. It also covers a page past the end.
func TestPlaylists(t *testing.T) {
	t.Parallel()

	server := newFakeServer(t, plextest.New(t, 0, [2]int{2, 0}))
	key, composite := plextest.Playlist("3")

	lists, total, err := server.Playlists(t.Context(), &catalog.PlaylistQuery{Sort: catalog.PlaylistName}, 0, 1)
	require.NoError(t, err)
	assert.Equal(t, 2, total)
	require.Len(t, lists, 1)
	assert.Equal(t, key, string(lists[0].RatingKey))
	assert.Equal(t, "Playlist 3", lists[0].Title)
	assert.Equal(t, 5, lists[0].LeafCount)
	assert.Equal(t, composite, lists[0].Art())

	lists, total, err = server.Playlists(t.Context(), &catalog.PlaylistQuery{Sort: catalog.PlaylistName}, 5, 1)
	require.NoError(t, err)
	assert.Equal(t, 2, total)
	assert.Empty(t, lists)
}

// TestPlaylistsSorted covers a page of the server's audio playlists in each order the server sorts
// them in, through the documented sort media query.
//
// The orders are by title, the most recently added first, and the most recently changed first.
func TestPlaylistsSorted(t *testing.T) {
	t.Parallel()

	server := newFakeServer(t, plextest.New(t, 0, [2]int{2, 0}))
	third, _ := plextest.Playlist("3")
	fourth, _ := plextest.Playlist("4")

	// tests lists each order with the rating keys it lists.
	tests := []struct {
		// want are the rating keys in order.
		want []string
		// order is what the page is asked for in.
		order catalog.PlaylistSort
	}{
		{order: catalog.PlaylistName, want: []string{third, fourth}},
		{order: catalog.PlaylistAdded, want: []string{fourth, third}},
		{order: catalog.PlaylistChanged, want: []string{third, fourth}},
	}

	for _, tt := range tests {
		lists, total, err := server.Playlists(t.Context(), &catalog.PlaylistQuery{Sort: tt.order}, 0, 5)
		require.NoError(t, err)
		assert.Equal(t, 2, total)
		assert.Equal(t, tt.want, keysOf(lists), tt.order.String())
	}
}

// TestPlaylistItems covers a playlist's entries in playlist order, page by page, with their files
// in the form listings give them, and an empty playlist.
func TestPlaylistItems(t *testing.T) {
	t.Parallel()

	server := newFakeServer(t, plextest.New(t, 0, [2]int{2, 0}))
	full, _ := plextest.Playlist("3")
	empty, _ := plextest.Playlist("4")

	entries, total, err := server.PlaylistItems(t.Context(), full, 0, 2)
	require.NoError(t, err)
	assert.Equal(t, 5, total)
	assert.Equal(t, []string{"333", "332"}, keysOf(entries))

	_, ok := entries[0].File()
	assert.True(t, ok)

	entries, _, err = server.PlaylistItems(t.Context(), full, 4, 2)
	require.NoError(t, err)
	assert.Equal(t, []string{"390"}, keysOf(entries))

	_, ok = entries[0].File()
	assert.False(t, ok)

	entries, total, err = server.PlaylistItems(t.Context(), empty, 0, 2)
	require.NoError(t, err)
	assert.Equal(t, 0, total)
	assert.Empty(t, entries)
}

// TestPlaylistFailures covers the refusals before any request of a key that is not a Plex key, a
// page of none, and an order the server does not sort playlists in. It also covers a playlist the
// server does not have.
func TestPlaylistFailures(t *testing.T) {
	t.Parallel()

	_, _, err := refusingServer(t).PlaylistItems(t.Context(), "../93", 0, 1)
	require.ErrorIs(t, err, errBadKey)

	_, _, err = refusingServer(t).PlaylistItems(t.Context(), "93", 0, 0)
	require.ErrorIs(t, err, errBadPage)

	_, _, err = refusingServer(t).Playlists(t.Context(), &catalog.PlaylistQuery{Sort: catalog.PlaylistName}, -1, 1)
	require.ErrorIs(t, err, errBadPage)

	for _, order := range []catalog.PlaylistSort{catalog.PlaylistSourceOrder, catalog.PlaylistTracks} {
		_, _, err = refusingServer(t).Playlists(t.Context(), &catalog.PlaylistQuery{Sort: order}, 0, 1)
		require.ErrorIs(t, err, catalog.ErrUnsupportedSort, order.String())
	}

	server := newFakeServer(t, plextest.New(t, 0, [2]int{2, 0}))

	_, _, err = server.PlaylistItems(t.Context(), "95", 0, 1)
	require.ErrorIs(t, err, ErrNotFound)
}

// TestMetadataArt covers a playlist's image, which is its own poster before the composite, or none.
func TestMetadataArt(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "/library/metadata/9/thumb/1", (&Metadata{
		Thumb:     "/library/metadata/9/thumb/1",
		Composite: "/playlists/9/composite/1",
	}).Art())
	assert.Equal(t, "/playlists/9/composite/1", (&Metadata{Composite: "/playlists/9/composite/1"}).Art())
	assert.Empty(t, (&Metadata{}).Art())
}

// playReports returns a client of a server that records the path and query of each request
// with the token in its header. The server refuses any other request with 401 and answers
// rating key 404 as missing.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *MediaServer: the client.
//   - func() []string: the path and query of each recorded request joined by a question mark.
func playReports(t *testing.T) (*MediaServer, func() []string) {
	t.Helper()

	var (
		mu   sync.Mutex
		seen []string
	)

	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Plex-Token") != testServerToken || strings.Contains(r.URL.RawQuery, testServerToken) {
			w.WriteHeader(http.StatusUnauthorized)

			return
		}

		mu.Lock()
		seen = append(seen, r.URL.Path+"?"+r.URL.RawQuery)
		mu.Unlock()

		if strings.Contains(r.URL.RawQuery, "404") {
			http.NotFound(w, r)

			return
		}

		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(fake.Close)

	server, err := NewMediaServer(httpx.NewClient(), fake.URL, testClient, secrets.New(testServerToken))
	require.NoError(t, err)

	return server, func() []string {
		mu.Lock()
		defer mu.Unlock()

		return append([]string(nil), seen...)
	}
}

// TestTimeline covers the timeline reports for playing and stopped. Each identifies the track and
// gives its length, with the position at the start, where the server counts no play of its own. The
// token goes only in a header.
func TestTimeline(t *testing.T) {
	t.Parallel()

	server, seen := playReports(t)

	require.NoError(t, server.Timeline(t.Context(), "330", TimelinePlaying, time.Minute))
	require.NoError(t, server.Timeline(t.Context(), "330", TimelineStopped, 0))

	assert.Equal(t, []string{
		"/:/timeline?duration=60000&key=%2Flibrary%2Fmetadata%2F330&ratingKey=330&state=playing&time=0",
		"/:/timeline?duration=0&key=%2Flibrary%2Fmetadata%2F330&ratingKey=330&state=stopped&time=0",
	}, seen())
}

// TestScrobble covers marking a track played in the library and a track the server does not
// have. It also covers the refusals of a key that is not a rating key and of an expired token.
func TestScrobble(t *testing.T) {
	t.Parallel()

	server, seen := playReports(t)

	require.NoError(t, server.Scrobble(t.Context(), "330"))
	require.ErrorIs(t, server.Scrobble(t.Context(), "404"), ErrNotFound)
	require.ErrorIs(t, server.Scrobble(t.Context(), "/library/parts/1"), errBadKey)
	require.ErrorIs(t, server.Timeline(t.Context(), "", TimelinePlaying, 0), errBadKey)

	assert.Equal(t, []string{
		"/:/scrobble?identifier=com.plexapp.plugins.library&key=330",
		"/:/scrobble?identifier=com.plexapp.plugins.library&key=404",
	}, seen())

	expired, err := NewMediaServer(httpx.NewClient(), server.base.String(), testClient, secrets.New("old"))
	require.NoError(t, err)
	require.ErrorIs(t, expired.Scrobble(t.Context(), "330"), ErrExpired)
}
