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
//   - a request with no origin may go to any address.
func TestWithOrigin(t *testing.T) {
	t.Parallel()

	local := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(local.Close)

	client := NewClient()

	require.NoError(t, get(t, t.Context(), client, local.URL), "no origin reaches anywhere")
	require.NoError(t, get(t, WithOrigin(t.Context(), "http://192.168.1.5/stream"), client, local.URL))
	require.NoError(t, get(t, WithOrigin(t.Context(), "http://nas.local/feed.xml"), client, local.URL))

	err := get(t, WithOrigin(t.Context(), "https://radio.example/stream"), NewClient(), local.URL)
	require.ErrorIs(t, err, errPrivateAddress)

	assert.Equal(t, t.Context(), WithOrigin(t.Context(), "::not a url"), "an address that does not parse adds no origin")
}

// TestWithPublicOrigin covers requests a public listing named. One to the local network is
// refused, and one to a public address is allowed.
func TestWithPublicOrigin(t *testing.T) {
	t.Parallel()

	local := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(local.Close)

	err := get(t, WithPublicOrigin(t.Context()), NewClient(), local.URL)
	require.ErrorIs(t, err, errPrivateAddress)

	from, ok := WithPublicOrigin(t.Context()).Value(originKey{}).(*startPoint)
	require.True(t, ok)
	require.NoError(t, from.control(false, false)("tcp", "93.184.216.34:443", nil))
}

// TestOriginControl covers the check on each address dialed. The origin's own host is reached
// whatever it resolves to, and when it resolves to a private address, its requests to the local
// network are allowed too. A proxy is always reached.
func TestOriginControl(t *testing.T) {
	t.Parallel()

	from := &startPoint{host: "music.example"}

	require.ErrorIs(t, from.control(false, false)("tcp", "10.0.0.7:80", nil), errPrivateAddress)
	require.NoError(t, from.control(false, false)("tcp", "93.184.216.34:443", nil))
	require.NoError(t, from.control(false, true)("tcp", "127.0.0.1:3128", nil), "a proxy is always reached")

	require.NoError(t, from.control(true, false)("tcp", "192.168.1.5:80", nil))
	assert.True(t, from.local.Load(), "an origin that resolved to a private address is local")
	require.NoError(t, from.control(false, false)("tcp", "10.0.0.7:80", nil))
}

// TestPublicAddr covers the addresses taken as public. It also covers the ones refused, which are
// on the local network, the loopback, a link-local network, or the shared address space, or are
// unspecified or multicast.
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

// TestProxyHosts covers the proxy hosts the environment names, with or without a scheme, and sets
// variables, so it runs alone.
func TestProxyHosts(t *testing.T) {
	// The names of Windows variables ignore case, so the empty ones are set first.
	t.Setenv("HTTPS_PROXY", "")
	t.Setenv("http_proxy", "")
	t.Setenv("HTTP_PROXY", "proxy.example:3128")
	t.Setenv("https_proxy", "http://Secure.Proxy:8080")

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

// TestPrivateIP covers the private, loopback, and link-local ranges of IPv4 and IPv6 counting as
// private. Tailscale's addresses in 100.64.0.0/10 and fd7a:115c:a1e0::/48 count too. Public
// addresses next to those ranges, host names, and garbage do not count.
func TestPrivateIP(t *testing.T) {
	t.Parallel()

	// tests lists each host and whether it is private.
	tests := []struct {
		// host is a host name or an IP address.
		host string
		// want is whether it is private.
		want bool
	}{
		{host: "10.0.0.5", want: true},
		{host: "172.16.0.1", want: true},
		{host: "172.31.255.254", want: true},
		{host: "192.168.1.5", want: true},
		{host: "127.0.0.1", want: true},
		{host: "169.254.10.20", want: true},
		{host: "::1", want: true},
		{host: "[::1]", want: true},
		{host: "fd12:3456:789a::1", want: true},
		{host: "fe80::1%eth0", want: true},
		{host: "::ffff:192.168.1.5", want: true},
		{host: "100.64.0.1", want: true},
		{host: "100.101.102.103", want: true},
		{host: "100.127.255.254", want: true},
		{host: "::ffff:100.101.102.103", want: true},
		{host: "fd7a:115c:a1e0::1", want: true},
		{host: "172.32.0.1", want: false},
		{host: "100.63.255.255", want: false},
		{host: "100.128.0.1", want: false},
		{host: "8.8.8.8", want: false},
		{host: "2001:4860:4860::8888", want: false},
		{host: "::ffff:8.8.8.8", want: false},
		{host: "localhost", want: false},
		{host: "nas.local", want: false},
		{host: "", want: false},
	}

	for _, test := range tests {
		t.Run(test.host, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, test.want, PrivateIP(test.host))
		})
	}
}

// TestPlainPublic covers http to public addresses and public names counting. Addresses with the
// https scheme, private addresses, Tailscale addresses, local names, and addresses that do not
// parse do not count.
func TestPlainPublic(t *testing.T) {
	t.Parallel()

	// tests lists each address and whether it is plain http to a host that may be public.
	tests := []struct {
		// url is the address.
		url string
		// want is whether it counts.
		want bool
	}{
		{url: "http://music.example.com", want: true},
		{url: "http://music.example.com:4533/navidrome", want: true},
		{url: "HTTP://Music.Example.com", want: true},
		{url: " http://203.0.113.7:8096 ", want: true},
		{url: "http://[2001:db8::7]:8096", want: true},
		{url: "http://music.local.example.com", want: true},
		{url: "http://100.128.0.1:4533", want: true},
		{url: "https://music.example.com", want: false},
		{url: "http://100.101.102.103:4533", want: false},
		{url: "http://[fd7a:115c:a1e0::1]:8096", want: false},
		{url: "http://192.168.1.5:4533", want: false},
		{url: "http://10.0.0.5", want: false},
		{url: "http://127.0.0.1:4533", want: false},
		{url: "http://[::1]:4533", want: false},
		{url: "http://[fd00::5]:8096", want: false},
		{url: "http://localhost:4533", want: false},
		{url: "http://music.localhost", want: false},
		{url: "http://nas.local:4533", want: false},
		{url: "http://music.home.lan", want: false},
		{url: "http://jellyfin.home.arpa", want: false},
		{url: "http://media.corp.internal", want: false},
		{url: "http://nas.localdomain", want: false},
		{url: "http://nas:4533", want: false},
		{url: "http://NAS.LOCAL.", want: false},
		{url: "ftp://music.example.com", want: false},
		{url: "music.example.com", want: false},
		{url: "http://", want: false},
		{url: "http://%zz", want: false},
	}

	for _, test := range tests {
		t.Run(test.url, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, test.want, PlainPublic(test.url))
		})
	}
}
