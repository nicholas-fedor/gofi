// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/private"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// newFeed starts a fake host of a feed titled title with one episode, which fails once failing is
// set. The host closes when the test ends.
//
// Parameters:
//   - t: the test.
//   - title: the podcast's title.
//   - failing: makes the feed fail while it is true.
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

// newPrivateFeed starts a fake host of a private feed titled title. It serves the feed only at its
// address with the token, either in its query string (/feed.xml?token=) or in its path
// (/p/<token>/feed.xml). The host closes when the test ends.
//
// Parameters:
//   - t: the test.
//   - title: the podcast's title.
//
// Returns:
//   - *httptest.Server: the host.
func newPrivateFeed(t *testing.T, title string) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if (r.URL.Path != "/feed.xml" || r.URL.Query().Get("token") != testToken) &&
			r.URL.Path != "/p/"+testToken+"/feed.xml" {
			http.NotFound(w, r)

			return
		}

		_, _ = fmt.Fprintf(w, `<rss version="2.0"><channel><title>%s</title><item><title>One</title>`+
			`<guid>g1</guid><enclosure url="https://cdn.example/1.mp3?sig=%s" type="audio/mpeg"/></item>`+
			`</channel></rss>`, title, testToken)
	}))
	t.Cleanup(server.Close)

	return server
}

// addURL adds a public feed by its URL.
//
// Parameters:
//   - t: the test.
//   - out: where the result is reported.
//   - data: the data directory.
//   - rawURL: the feed's address.
//
// Returns:
//   - error: the command's failure.
func addURL(t *testing.T, out io.Writer, data, rawURL string) error {
	t.Helper()

	return addPodcast(t.Context(), out, data, feedArg{url: rawURL, private: false}, newOptions(t).opts)
}

// TestAddAsks covers podcast add -, which asks for the URL:
//   - a private URL with a token in its query string is kept in the secrets store. The database
//     keeps only the address without the token.
//   - a URL marked private keeps only its scheme and host in the database.
//   - a public URL is added as podcast add URL adds it.
func TestAddAsks(t *testing.T) {
	t.Parallel()

	host := newPrivateFeed(t, "Members Only")
	public := newFeed(t, "Public", &atomic.Bool{})

	tests := []struct {
		// name names the case.
		name string
		// answer is the URL typed in.
		answer string
		// private marks the feed private.
		private bool
		// shown is what the list shows of the address.
		shown string
		// kept reports whether the secrets store keeps the URL.
		kept bool
	}{
		{name: "query", answer: host.URL + "/feed.xml?token=" + testToken, shown: host.URL + "/feed.xml", kept: true},
		{
			name: "marked private", answer: host.URL + "/p/" + testToken + "/feed.xml", private: true, shown: host.URL,
			kept: true,
		},
		{name: "public", answer: "  " + public + "  ", shown: public, kept: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			data := t.TempDir()
			used := newOptions(t, tt.answer)

			var out bytes.Buffer

			require.NoError(t, addPodcast(t.Context(), &out, data, feedArg{url: "-", private: tt.private}, used.opts))
			assert.Contains(t, out.String(), "Added ")
			assert.Equal(t, int64(1), used.asked.Load())

			sess, err := session.OpenReadOnly(t.Context(), data)
			require.NoError(t, err)

			t.Cleanup(func() { _ = sess.Close() })

			out.Reset()
			require.NoError(t, listPodcasts(t.Context(), &out, sess))
			assert.Contains(t, out.String(), tt.shown+"\n")
			assert.NotContains(t, out.String(), testToken)

			if tt.kept {
				all, listErr := podcasts.List(t.Context(), sess.Store)
				require.NoError(t, listErr)
				require.Len(t, all, 1)
				assert.True(t, all[0].Private)
				assert.Equal(t, map[string]secrets.Secret{private.FeedItem(all[0].ID): secrets.New(tt.answer)},
					used.creds.Items())
			} else {
				assert.Empty(t, used.creds.Items())
				assert.Zero(t, used.opened.Load(), "a public feed never opens the store")
			}
		})
	}
}

// TestAddRefusesPrivateURL covers a private feed's URL on the command line. That is one with a
// token in its query string or user info, or one marked private, each of which is refused naming
// podcast add
// - without repeating the URL and before anything asks, opens, or fetches.
func TestAddRefusesPrivateURL(t *testing.T) {
	t.Parallel()

	host := newPrivateFeed(t, "Members Only")

	for _, feed := range []feedArg{
		{url: host.URL + "/feed.xml?token=" + testToken, private: false},
		{url: strings.Replace(host.URL, "http://", "http://u:"+testToken+"@", 1) + "/feed.xml", private: false},
		{url: host.URL + "/p/" + testToken + "/feed.xml", private: true},
	} {
		data := t.TempDir()
		used := newOptions(t)

		err := addPodcast(t.Context(), &bytes.Buffer{}, data, feed, used.opts)
		require.ErrorIs(t, err, errPrivateArg)
		assert.Contains(t, err.Error(), "gofi podcast add -")
		assert.NotContains(t, err.Error(), testToken)
		assert.Zero(t, used.asked.Load())
		assert.Zero(t, used.opened.Load())

		_, statErr := os.Stat(filepath.Join(data, "gofi.db"))
		require.ErrorIs(t, statErr, os.ErrNotExist, "no database is opened")
	}
}

// TestAddPrivateFailsClosed covers a private feed with no secrets store. The add is refused, and
// the database keeps no podcast.
func TestAddPrivateFailsClosed(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	host := newPrivateFeed(t, "Members Only")
	used := newOptions(t, host.URL+"/feed.xml?token="+testToken)
	used.creds.SetDown(true)

	err := addPodcast(t.Context(), &bytes.Buffer{}, data, feedArg{url: "-", private: false}, used.opts)
	require.ErrorIs(t, err, private.ErrNoSecrets)
	assert.NotContains(t, err.Error(), testToken)

	sess, err := session.OpenReadOnly(t.Context(), data)
	require.NoError(t, err)

	t.Cleanup(func() { _ = sess.Close() })

	all, err := podcasts.List(t.Context(), sess.Store)
	require.NoError(t, err)
	assert.Empty(t, all)
}

// TestAddReports covers these cases:
//   - the report of an add, which counts the episodes.
//   - a feed added twice.
//   - a question with no answer.
//   - a report that cannot be written, which fails the command.
func TestAddReports(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	feed := newFeed(t, "Alpha", &atomic.Bool{})

	var out bytes.Buffer

	require.NoError(t, addURL(t, &out, data, feed))
	assert.Equal(t, "Added Alpha, 1 episode.\n", out.String())

	require.ErrorIs(t, addURL(t, &out, data, feed), podcasts.ErrExists)
	require.ErrorIs(t, addPodcast(t.Context(), &out, data, feedArg{url: "-", private: false}, newOptions(t).opts),
		errNoAnswer)
	require.ErrorIs(t, addURL(t, failingWriter{}, data, newFeed(t, "Gamma", &atomic.Bool{})), errFull)
}
