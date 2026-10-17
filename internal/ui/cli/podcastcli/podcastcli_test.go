// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcastcli

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// errFull is what a full disk fails a write with.
var errFull = errors.New("disk full")

// failingWriter fails every write.
type failingWriter struct{}

// Write fails.
func (failingWriter) Write([]byte) (int, error) {
	return 0, errFull
}

// newFeed starts a fake host of a feed titled title with one episode, which fails once failing
// is set. The test closes it.
//
// Parameters:
//   - t: the test.
//   - title: the podcast's title.
//   - failing: makes the feed fail when it holds true.
//
// Returns:
//   - string: the feed's address.
func newFeed(t *testing.T, title string, failing *atomic.Bool) string {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if failing.Load() {
			w.WriteHeader(http.StatusBadGateway)

			return
		}

		_, _ = fmt.Fprintf(w, `<rss version="2.0"><channel><title>%s</title><item><title>One</title>`+
			`<guid>g1</guid><enclosure url="https://cdn.example/1.mp3" type="audio/mpeg"/></item></channel></rss>`, title)
	}))
	t.Cleanup(server.Close)

	return server.URL + "/feed.xml"
}

// TestRefreshReports covers a refresh of several podcasts: each is reported, a failure among them
// makes the command fail after the report, and a data directory without podcasts says so.
func TestRefreshReports(t *testing.T) {
	t.Parallel()

	data := t.TempDir()

	var out bytes.Buffer

	require.NoError(t, Refresh(t.Context(), &out, data, "", newOptions(t).opts))
	assert.Equal(t, "No podcasts yet. Add one with gofi podcast add.\n", out.String())

	var broken atomic.Bool

	require.NoError(t, addURL(t, &out, data, newFeed(t, "Alpha", &broken)))
	require.NoError(t, addURL(t, &out, data, newFeed(t, "Beta", &atomic.Bool{})))
	assert.Contains(t, out.String(), "Added Alpha, 1 episode.\n")

	broken.Store(true)
	out.Reset()

	err := Refresh(t.Context(), &out, data, "", newOptions(t).opts)
	require.ErrorIs(t, err, ErrSomeFailed)
	assert.Contains(t, out.String(), "Alpha: could not refresh: the server refused the feed: HTTP 502\n")
	assert.Contains(t, out.String(), "Beta: up to date\n")

	require.ErrorIs(t, Remove(t.Context(), &out, data, "Gamma", newOptions(t).opts), podcasts.ErrNoPodcast)
	require.ErrorIs(t, addURL(t, failingWriter{}, data, newFeed(t, "Gamma", &atomic.Bool{})), errFull)
}

// TestRefreshText covers how a refresh is described.
func TestRefreshText(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "up to date", refreshText(&podcasts.Refreshed{}))
	assert.Equal(t, "1 new episode", refreshText(&podcasts.Refreshed{New: 1, Changed: true}))
	assert.Equal(t, "3 new episodes", refreshText(&podcasts.Refreshed{New: 3, Changed: true}))
	assert.Equal(t, "could not refresh: disk full", refreshText(&podcasts.Refreshed{Err: errFull}))
}
