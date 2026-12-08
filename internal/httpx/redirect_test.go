// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package httpx

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/httpx/httpxtest"
)

// referers is a server that responds to each request with 200 and records the Referer header of
// the last one.
type referers struct {
	// server is the HTTP server.
	server *httptest.Server
	// last is the Referer header of the last request.
	last atomic.Pointer[string]
	// hits counts the requests.
	hits atomic.Int64
}

// testSecret is the credential the redirect tests send.
const testSecret = "s3cret-token"

// errVeto is the error of a CheckRedirect the client already had.
var errVeto = errors.New("vetoed")

// TestCheckRedirect covers which redirects the guard follows and which it refuses. It follows a
// redirect on the same server that keeps or upgrades the scheme, with the default ports of the
// schemes treated alike. It refuses another host, another port, any step from https to plain
// http, and a chain longer than ten redirects.
func TestCheckRedirect(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// name names the case.
		name string
		// via lists the URLs requested so far, oldest first.
		via []string
		// target is the URL the redirect leads to.
		target string
		// want is the error the guard returns, or nil when it follows the redirect.
		want error
	}{
		{name: "same path elsewhere", via: []string{"http://music.example/a"}, target: "http://music.example/b"},
		{name: "upgrade", via: []string{"http://music.example/a"}, target: "https://music.example/a"},
		{name: "upgrade with default ports", via: []string{"http://music.example:80/a"}, target: "https://music.example:443/a"},
		{name: "host case", via: []string{"https://Music.Example/a"}, target: "https://music.example/b"},
		{name: "first request", via: nil, target: "https://music.example/a"},
		{
			name: "downgrade", via: []string{"https://music.example/a"}, target: "http://music.example/a",
			want: errUnsafeRedirect,
		},
		{
			name: "downgrade after an upgrade", via: []string{"http://music.example/a", "https://music.example/a"},
			target: "http://music.example/a", want: errUnsafeRedirect,
		},
		{
			name: "another host", via: []string{"https://music.example/a"}, target: "https://other.example/a",
			want: errUnsafeRedirect,
		},
		{
			name: "another port", via: []string{"http://nas.lan:4533/a"}, target: "http://nas.lan:4534/a",
			want: errUnsafeRedirect,
		},
		{
			name: "upgrade to another port", via: []string{"http://nas.lan:8096/a"}, target: "https://nas.lan:8920/a",
			want: errUnsafeRedirect,
		},
		{
			name: "too many", via: strings.Fields(strings.Repeat("https://music.example/a ", maxRedirects)),
			target: "https://music.example/b", want: errRedirectLoop,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			via := make([]*http.Request, 0, len(tt.via))
			for _, raw := range tt.via {
				via = append(via, httptest.NewRequestWithContext(t.Context(), http.MethodGet, raw, nil))
			}

			err := checkRedirect(httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.target, nil), via)
			if tt.want == nil {
				require.NoError(t, err)

				return
			}

			require.ErrorIs(t, err, tt.want)
		})
	}
}

// TestCheckRedirectRedacts covers a refusal that includes both addresses without their queries,
// where a source's credentials travel.
func TestCheckRedirectRedacts(t *testing.T) {
	t.Parallel()

	from := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "https://music.example/rest/ping?t="+testSecret, nil)
	to := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://other.example/rest/ping?t="+testSecret, nil)

	err := checkRedirect(to, []*http.Request{from})
	require.ErrorIs(t, err, errUnsafeRedirect)
	assert.NotContains(t, err.Error(), testSecret)
	assert.Contains(t, err.Error(), "https://music.example/rest/ping to http://other.example/rest/ping")
}

// TestGuard covers a credential staying on its server. A redirect to another server over https
// or plain http reaches nothing and fails without the credential in its error. The client passed
// in still follows it and leaks the credential, which shows the test can fail. A redirect on the
// same server is followed.
func TestGuard(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		// name names the case.
		name string
		// start starts the server that redirects to target.
		start func(t *testing.T, target string, status int) *httptest.Server
	}{
		{name: "plain http", start: httpxtest.NewRedirect},
		{name: "https to plain http", start: httpxtest.NewTLSRedirect},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			guardedRec, plainRec := httpxtest.NewRecorder(t), httpxtest.NewRecorder(t)

			guarded := tt.start(t, guardedRec.URL(), http.StatusFound)
			refused, err := Guard(guarded.Client()).Do(credentialed(t, guarded.URL))
			require.ErrorIs(t, err, errUnsafeRedirect)
			require.NotNil(t, refused, "net/http returns the redirect itself along with the error")
			require.NoError(t, refused.Body.Close())
			assert.NotContains(t, Redact(err).Error(), testSecret)
			assert.Empty(t, guardedRec.Requests(), "the other server hears nothing")

			plain := tt.start(t, plainRec.URL(), http.StatusFound)
			resp, err := plain.Client().Do(credentialed(t, plain.URL))
			require.NoError(t, err)
			require.NoError(t, resp.Body.Close())
			assert.True(t, plainRec.Carried(testSecret), "without the guard the credential leaks")
		})
	}

	moved := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/old" {
			http.Redirect(w, req, "/new", http.StatusMovedPermanently)

			return
		}

		_, _ = w.Write([]byte(req.URL.Path))
	}))
	t.Cleanup(moved.Close)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, moved.URL+"/old", http.NoBody)
	require.NoError(t, err)

	resp, err := Guard(moved.Client()).Do(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	assert.Equal(t, "/new", resp.Request.URL.Path, "a redirect on the same server is followed")
}

// TestGuardKeepsCheckRedirect covers a CheckRedirect the client already had running after the
// guard allows a redirect, and the client passed in keeping its own.
func TestGuardKeepsCheckRedirect(t *testing.T) {
	t.Parallel()

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return errVeto }}
	guarded := Guard(client)

	from := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "https://music.example/a", nil)
	to := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "https://music.example/b", nil)

	require.ErrorIs(t, guarded.CheckRedirect(to, []*http.Request{from}), errVeto)
	require.ErrorIs(t, client.CheckRedirect(to, []*http.Request{from}), errVeto)
	assert.NotSame(t, client, guarded)
}

// credentialed returns a GET for base with the test credential in a header and the query.
//
// Parameters:
//   - t: the test.
//   - base: the server address.
//
// Returns:
//   - *http.Request: the request.
func credentialed(t *testing.T, base string) *http.Request {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, base+"/rest/ping?t="+testSecret, http.NoBody)
	require.NoError(t, err)

	req.Header.Set("X-Plex-Token", testSecret)

	return req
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

	require.ErrorIs(t, err, errDowngradeRedirect)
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

// TestPrivateKeepsCheckRedirect covers a client that already vetoes redirects. The private copy
// still runs that client's check once it allows a redirect, and the original client is left as it
// was.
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
