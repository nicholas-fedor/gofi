// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"net/http"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// scrobbles returns a fake server that records the query of every scrobble call, and answers
// a song it does not have with error 70.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Client: a client of the server.
//   - func() []url.Values: the recorded queries, in order.
func scrobbles(t *testing.T) (*Client, func() []url.Values) {
	t.Helper()

	var (
		mu   sync.Mutex
		seen []url.Values
	)

	server := fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/scrobble" {
			http.NotFound(w, r)

			return
		}

		query := r.URL.Query()

		mu.Lock()
		seen = append(seen, url.Values{
			"id": query["id"], "time": query["time"], "submission": query["submission"],
		})
		mu.Unlock()

		if query.Get("id") != "song-1" {
			writeJSON(w, `{"subsonic-response":{"status":"failed","version":"1.16.1",
				"error":{"code":70,"message":"Song not found"}}}`)

			return
		}

		writeJSON(w, `{"subsonic-response":{"status":"ok","version":"1.16.1"}}`)
	})

	return newClient(t, server, testPassword), func() []url.Values {
		mu.Lock()
		defer mu.Unlock()

		return append([]url.Values(nil), seen...)
	}
}

// TestNowPlaying covers the now-playing report, a scrobble call that is no submission and
// carries no time. It also covers the server's not found for a song it does not have.
func TestNowPlaying(t *testing.T) {
	t.Parallel()

	client, seen := scrobbles(t)

	require.NoError(t, client.NowPlaying(t.Context(), "song-1"))
	require.ErrorIs(t, client.NowPlaying(t.Context(), "song-2"), ErrNotFound)

	assert.Equal(t, []url.Values{
		{"id": {"song-1"}, "time": nil, "submission": {"false"}},
		{"id": {"song-2"}, "time": nil, "submission": {"false"}},
	}, seen())
}

// TestScrobble covers the play report, a submission that carries when the play started in
// milliseconds. It also covers the server's not found for a song it does not have.
func TestScrobble(t *testing.T) {
	t.Parallel()

	client, seen := scrobbles(t)
	at := time.UnixMilli(1_700_000_000_123)

	require.NoError(t, client.Scrobble(t.Context(), "song-1", at))
	require.ErrorIs(t, client.Scrobble(t.Context(), "song-2", at), ErrNotFound)

	assert.Equal(t, []url.Values{
		{"id": {"song-1"}, "time": {"1700000000123"}, "submission": {"true"}},
		{"id": {"song-2"}, "time": {"1700000000123"}, "submission": {"true"}},
	}, seen())
}
