// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package httpx

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// get sends a GET request to target under ctx through client.
//
// Parameters:
//   - t: the test.
//   - ctx: the request's context.
//   - client: the client.
//   - target: the address.
//
// Returns:
//   - error: the request's failure, or nil once the body is closed.
func get(t *testing.T, ctx context.Context, client *http.Client, target string) error {
	t.Helper()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, http.NoBody)
	require.NoError(t, err)

	resp, err := client.Do(req)
	if err != nil {
		return err
	}

	return resp.Body.Close()
}

// TestWithOrigin covers requests through a client under an origin:
//   - a request a public origin leads to an address on the local network is refused.
//   - a request from a local origin reaches that address.
//   - a request with no origin reaches anywhere.
func TestWithOrigin(t *testing.T) {
	t.Parallel()

	local := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(local.Close)

	client := NewClient()

	require.NoError(t, get(t, t.Context(), client, local.URL), "no origin reaches anywhere")
	require.NoError(t, get(t, WithOrigin(t.Context(), "http://192.168.1.5/stream"), client, local.URL))
	require.NoError(t, get(t, WithOrigin(t.Context(), "http://nas.local/feed.xml"), client, local.URL))

	err := get(t, WithOrigin(t.Context(), "https://radio.example/stream"), NewClient(), local.URL)
	require.ErrorIs(t, err, ErrPrivateAddress)

	assert.Equal(t, t.Context(), WithOrigin(t.Context(), "::not a url"), "an address that does not parse adds no origin")
}

// TestOriginControl covers the check on each address dialed. The origin's own host is reached
// whatever it resolves to. Resolving to a private address marks the origin local, and then its
// requests reach the local network too. A proxy is always reached.
func TestOriginControl(t *testing.T) {
	t.Parallel()

	from := &startPoint{host: "music.example"}

	require.ErrorIs(t, from.control(false, false)("tcp", "10.0.0.7:80", nil), ErrPrivateAddress)
	require.NoError(t, from.control(false, false)("tcp", "93.184.216.34:443", nil))
	require.NoError(t, from.control(false, true)("tcp", "127.0.0.1:3128", nil), "a proxy is always reached")

	require.NoError(t, from.control(true, false)("tcp", "192.168.1.5:80", nil))
	assert.True(t, from.local.Load(), "an origin that resolved to a private address is local")
	require.NoError(t, from.control(false, false)("tcp", "10.0.0.7:80", nil))
}

// TestPublicAddr covers the addresses taken as public. It also covers those that are not: the
// local network, the loopback, a link-local network or the shared address space, and
// unspecified or multicast addresses.
func TestPublicAddr(t *testing.T) {
	t.Parallel()

	for raw, want := range map[string]bool{
		"93.184.216.34":        true,
		"2606:2800:220:1::248": true,
		"10.1.2.3":             false,
		"172.16.0.1":           false,
		"192.168.1.1":          false,
		"127.0.0.1":            false,
		"::1":                  false,
		"169.254.169.254":      false,
		"fe80::1":              false,
		"100.100.1.1":          false,
		"fd7a:115c:a1e0::1":    false,
		"0.0.0.0":              false,
		"::":                   false,
		"224.0.0.1":            false,
		"ff02::1":              false,
		"::ffff:192.168.1.1":   false,
		"::ffff:93.184.216.34": true,
	} {
		assert.Equal(t, want, publicAddr(netip.MustParseAddr(raw)), raw)
	}
}

// TestProxyHosts covers the proxy hosts the environment names, with or without a scheme. It sets
// variables, so it runs alone.
func TestProxyHosts(t *testing.T) {
	t.Setenv("HTTP_PROXY", "proxy.example:3128")
	t.Setenv("https_proxy", "http://Secure.Proxy:8080")
	t.Setenv("HTTPS_PROXY", "")
	t.Setenv("http_proxy", "")

	assert.Equal(t, map[string]bool{"proxy.example": true, "secure.proxy": true}, proxyHosts())
}

// TestOriginKeepsCanceling covers a context WithOrigin made still ending as its parent does.
func TestOriginKeepsCanceling(t *testing.T) {
	t.Parallel()

	parent, cancel := context.WithCancel(t.Context())
	ctx := WithOrigin(parent, "https://radio.example/stream")

	cancel()
	require.ErrorIs(t, ctx.Err(), context.Canceled)
}
