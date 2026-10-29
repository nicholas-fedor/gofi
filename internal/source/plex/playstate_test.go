// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// playReports returns a client of a server that records the path and query of each request
// with the token in its header. The server refuses any other request with 401 and answers
// rating key 404 as missing.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Server: the client.
//   - func() []string: each recorded request, as its path, a question mark and its query.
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

// TestTimeline covers the timeline reports, playing and stopped. Each names the track and its
// length with the position at the start, so the server counts no play of its own. The token
// goes only in a header.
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
	require.ErrorIs(t, server.Scrobble(t.Context(), "/library/parts/1"), ErrBadKey)
	require.ErrorIs(t, server.Timeline(t.Context(), "", TimelinePlaying, 0), ErrBadKey)

	assert.Equal(t, []string{
		"/:/scrobble?identifier=com.plexapp.plugins.library&key=330",
		"/:/scrobble?identifier=com.plexapp.plugins.library&key=404",
	}, seen())

	expired, err := NewMediaServer(httpx.NewClient(), server.base.String(), testClient, secrets.New("old"))
	require.NoError(t, err)
	require.ErrorIs(t, expired.Scrobble(t.Context(), "330"), ErrExpired)
}
