// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package httpx

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/httpx/httpxtest"
)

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
			want: ErrUnsafeRedirect,
		},
		{
			name: "downgrade after an upgrade", via: []string{"http://music.example/a", "https://music.example/a"},
			target: "http://music.example/a", want: ErrUnsafeRedirect,
		},
		{
			name: "another host", via: []string{"https://music.example/a"}, target: "https://other.example/a",
			want: ErrUnsafeRedirect,
		},
		{
			name: "another port", via: []string{"http://nas.lan:4533/a"}, target: "http://nas.lan:4534/a",
			want: ErrUnsafeRedirect,
		},
		{
			name: "upgrade to another port", via: []string{"http://nas.lan:8096/a"}, target: "https://nas.lan:8920/a",
			want: ErrUnsafeRedirect,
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

// TestCheckRedirectRedacts covers a refusal naming both addresses without their queries, where
// a source's credentials travel.
func TestCheckRedirectRedacts(t *testing.T) {
	t.Parallel()

	from := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "https://music.example/rest/ping?t="+testSecret, nil)
	to := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://other.example/rest/ping?t="+testSecret, nil)

	err := checkRedirect(to, []*http.Request{from})
	require.ErrorIs(t, err, ErrUnsafeRedirect)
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
			require.ErrorIs(t, err, ErrUnsafeRedirect)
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
