// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package httpx

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestPrivateIP covers the private, loopback and link-local ranges of IPv4 and IPv6 counting as
// private, Tailscale's addresses in 100.64.0.0/10 and fd7a:115c:a1e0::/48 counting too, and
// public addresses just outside them, host names and garbage not counting.
func TestPrivateIP(t *testing.T) {
	t.Parallel()

	// tests lists each host and whether it is private.
	tests := []struct {
		// host is the host.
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

// TestPlainPublic covers http to public addresses and public names counting, and https, private
// addresses, Tailscale addresses, local names and addresses that do not parse not counting.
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
