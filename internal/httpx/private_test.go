// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package httpx

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// referers is a server that answers every request with 200 and records the Referer header of
// the last one.
type referers struct {
	// server is the HTTP server.
	server *httptest.Server
	// last is the Referer header of the last request.
	last atomic.Pointer[string]
	// hits counts the requests.
	hits atomic.Int64
}

// newReferers starts a server that records the Referer of each request, closed when the test
// ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *referers: the server.
func newReferers(t *testing.T) *referers {
	t.Helper()

	target := &referers{server: nil, last: atomic.Pointer[string]{}, hits: atomic.Int64{}}
	target.server = httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		referer := r.Header.Get(refererHeader)
		target.last.Store(&referer)
		target.hits.Add(1)
	}))
	t.Cleanup(target.server.Close)

	return target
}

// redirector returns a handler that redirects every request to target.
//
// Parameters:
//   - target: where the redirect leads.
//
// Returns:
//   - [http.Handler]: the handler.
func redirector(target string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target, http.StatusFound)
	})
}

// redirectTo starts a plain http server that redirects every request to target, closed when the
// test ends.
//
// Parameters:
//   - t: the test.
//   - target: where the redirect leads.
//
// Returns:
//   - *httptest.Server: the server.
func redirectTo(t *testing.T, target string) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(redirector(target))
	t.Cleanup(server.Close)

	return server
}

// TestPrivateDropsReferer covers a redirect to another server: net/http sends the previous
// address with its query string as the Referer, while a private client and a NoReferer one
// follow the redirect without it.
func TestPrivateDropsReferer(t *testing.T) {
	t.Parallel()

	target := newReferers(t)
	feed := redirectTo(t, target.server.URL+"/audio.mp3").URL + "/feed.xml?auth=" + testSecret

	for name, client := range map[string]*http.Client{
		"plain": NewClient(), "private": Private(NewClient()), "no referer": NoReferer(NewClient()),
	} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, feed, http.NoBody)
		require.NoError(t, err)

		resp, err := client.Do(req)
		require.NoError(t, err, name)
		require.NoError(t, resp.Body.Close())

		referer := target.last.Load()
		require.NotNil(t, referer)

		if name == "plain" {
			assert.Contains(t, *referer, testSecret, "net/http sends the token along")
		} else {
			assert.Empty(t, *referer, "%s sends no Referer", name)
		}
	}
}

// TestPrivateRefusesDowngrade covers a redirect from https to plain http. A private client
// refuses it before anything reaches the plain server, and its error names neither address.
func TestPrivateRefusesDowngrade(t *testing.T) {
	t.Parallel()

	target := newReferers(t)
	secure := httptest.NewTLSServer(redirector(target.server.URL + "/audio.mp3"))
	t.Cleanup(secure.Close)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, secure.URL+"/feed?auth="+testSecret,
		http.NoBody)
	require.NoError(t, err)

	resp, err := Private(secure.Client()).Do(req)
	if resp != nil {
		_ = resp.Body.Close()
	}

	require.ErrorIs(t, err, ErrDowngradeRedirect)
	assert.NotContains(t, Redact(err).Error(), testSecret)
	assert.Zero(t, target.hits.Load(), "nothing reached the plain server")
}

// TestNoRefererFollowsDowngrade covers a NoReferer client following a redirect from https to
// plain http, as a station's stream may need. It also covers the client refusing a chain past
// ten redirects.
func TestNoRefererFollowsDowngrade(t *testing.T) {
	t.Parallel()

	target := newReferers(t)
	secure := httptest.NewTLSServer(redirector(target.server.URL + "/stream"))
	t.Cleanup(secure.Close)

	client := NoReferer(secure.Client())

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, secure.URL+"/listen?key="+testSecret,
		http.NoBody)
	require.NoError(t, err)

	resp, err := client.Do(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	assert.Equal(t, int64(1), target.hits.Load())

	var loop *httptest.Server

	loop = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, loop.URL, http.StatusFound)
	}))
	t.Cleanup(loop.Close)

	req, err = http.NewRequestWithContext(t.Context(), http.MethodGet, loop.URL, http.NoBody)
	require.NoError(t, err)

	resp, err = NoReferer(NewClient()).Do(req)
	if resp != nil {
		_ = resp.Body.Close()
	}

	require.ErrorIs(t, err, errRedirectLoop)
}

// TestCheckPrivateRedirect covers the redirects a private client follows: the first request,
// another server, an upgrade, and a chain of up to ten. The eleventh is refused.
func TestCheckPrivateRedirect(t *testing.T) {
	t.Parallel()

	request := func(raw string) *http.Request {
		return httptest.NewRequestWithContext(t.Context(), http.MethodGet, raw, nil)
	}

	require.NoError(t, checkPrivateRedirect(request("https://a.example/feed"), nil))
	require.NoError(t, checkPrivateRedirect(request("https://cdn.example/1.mp3"),
		[]*http.Request{request("https://a.example/feed")}))
	require.NoError(t, checkPrivateRedirect(request("https://a.example/feed"),
		[]*http.Request{request("http://a.example/feed")}))

	via := make([]*http.Request, 0, maxRedirects)
	for range maxRedirects {
		via = append(via, request("https://a.example/feed"))
	}

	require.ErrorIs(t, checkPrivateRedirect(request("https://a.example/feed"), via), errRedirectLoop)
}

// TestPrivateKeepsCheckRedirect covers a client that already vetoes redirects: the private copy
// still asks it once it allows one, and the original client is left as it was.
func TestPrivateKeepsCheckRedirect(t *testing.T) {
	t.Parallel()

	target := newReferers(t)
	feed := redirectTo(t, target.server.URL).URL

	base := NewClient()
	base.CheckRedirect = func(*http.Request, []*http.Request) error { return errVeto }

	private := Private(base)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, feed, http.NoBody)
	require.NoError(t, err)

	resp, err := private.Do(req)
	if resp != nil {
		_ = resp.Body.Close()
	}

	require.ErrorIs(t, err, errVeto)
	assert.Zero(t, target.hits.Load())
	assert.NotNil(t, base.CheckRedirect)
}
