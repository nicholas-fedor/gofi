// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package httpx

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPinned covers a pinned client, which sends only the requests its allow takes.
//
// A request it refuses fails before anything is sent, with a refusal that includes the host. A
// redirect to a refused address is refused too.
func TestPinned(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)

		if r.URL.Path == "/away" {
			http.Redirect(w, r, "http://localhost:"+r.URL.Port()+"/landed", http.StatusFound)

			return
		}

		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)

	served, err := url.Parse(server.URL)
	require.NoError(t, err)

	allow := func(target *url.URL) bool { return target.Host == served.Host }
	client := Pinned(server.Client(), allow)

	// get requests a path of the server through a client.
	get := func(c *http.Client, path string) (*http.Response, error) {
		req, reqErr := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+path, http.NoBody)
		require.NoError(t, reqErr)

		return c.Do(req)
	}

	resp, err := get(client, "/ok")
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	assert.Equal(t, http.StatusNoContent, resp.StatusCode)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://elsewhere.example/x", http.NoBody)
	require.NoError(t, err)

	_, err = client.Do(req) //nolint:bodyclose // A refused request has no response.
	require.ErrorIs(t, err, errOffHost)
	require.ErrorContains(t, err, "elsewhere.example")

	before := hits.Load()

	_, err = get(client, "/away") //nolint:bodyclose // A refused redirect has no response.
	require.ErrorIs(t, err, errOffHost)
	assert.Equal(t, before+1, hits.Load(), "the redirect's target is never sent")
}

// TestPinnedDefaultTransport covers a client without a transport of its own, which a pinned copy
// sends through the default transport.
func TestPinnedDefaultTransport(t *testing.T) {
	t.Parallel()

	pinnedClient := Pinned(&http.Client{}, func(*url.URL) bool { return false })

	transport, ok := pinnedClient.Transport.(pinned)
	require.True(t, ok)
	assert.Equal(t, http.DefaultTransport, transport.next)
}

// TestInDomains covers a host in a domain, which is the domain itself or one of its subdomains, in
// any case. A host that only ends with the domain's name is not in it.
func TestInDomains(t *testing.T) {
	t.Parallel()

	domains := []string{"ytimg.com", "googleusercontent.com"}

	for host, want := range map[string]bool{
		"ytimg.com": true, "i.ytimg.com": true, "I9.YTIMG.COM": true, "lh3.googleusercontent.com": true,
		"notytimg.com": false, "ytimg.com.evil.example": false, "": false,
	} {
		assert.Equal(t, want, InDomains(host, domains), host)
	}
}
