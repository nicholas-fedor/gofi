// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package httpx

import (
	"net/netip"
	"net/url"
	"strings"
)

var (
	// localNames are the host names that resolve on the user's own network by convention, along
	// with the domains whose names do: localhost and its subdomains (RFC 6761), mDNS names (RFC
	// 6762), the home network domain (RFC 8375), the private-use internal domain, and the lan and
	// localdomain names home routers hand out.
	localNames = []string{"localhost", "local", "lan", "home.arpa", "internal", "localdomain"}
	// sharedSpace is the shared address space of RFC 6598, 100.64.0.0/10, where Tailscale gives
	// each device its IPv4 address.
	sharedSpace = netip.MustParsePrefix("100.64.0.0/10")
)

// PrivateIP reports whether host is an IP address on a private network (RFC 1918 or RFC 4193),
// a loopback address, a link-local one, or one in the shared address space 100.64.0.0/10
// (RFC 6598). Tailscale gives its devices addresses there and in RFC 4193's fd7a:115c:a1e0::/48.
// Its WireGuard tunnels encrypt the traffic between them, so plain http to such an address does
// not cross the network in the clear. A host name is never private here, because it could
// resolve to any address.
//
// Parameters:
//   - host: the host, as [url.URL.Hostname] returns it, such as 192.168.1.5 or fe80::1%eth0.
//
// Returns:
//   - bool: whether host is such an address.
func PrivateIP(host string) bool {
	addr, err := netip.ParseAddr(strings.TrimSuffix(strings.TrimPrefix(host, "["), "]"))
	if err != nil {
		return false
	}

	addr = addr.Unmap()

	return addr.IsPrivate() || addr.IsLoopback() || addr.IsLinkLocalUnicast() || sharedSpace.Contains(addr)
}

// PlainPublic reports whether rawURL is plain http to an address that may be public, where
// credentials would cross networks the user does not control unencrypted. It is false for an
// http URL whose host is an address [PrivateIP] accepts, a Tailscale address included. It is
// false too for a host that resolves on the user's own network by convention, such as nas.local,
// music.home.lan or a name without a dot. Neither is an https URL, or one that does not parse.
//
// Parameters:
//   - rawURL: the server address, such as http://music.example.com:4533.
//
// Returns:
//   - bool: whether the address is plain http to a host that may be public.
func PlainPublic(rawURL string) bool {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsed.Scheme != "http" || parsed.Hostname() == "" {
		return false
	}

	host := parsed.Hostname()

	_, err = netip.ParseAddr(host)
	if err == nil {
		return !PrivateIP(host)
	}

	return !localName(host)
}

// localName reports whether a host name resolves on the user's own network by convention. One
// such name has no dot, so only a local resolver answers it. Another is one of localhost, local,
// lan, home.arpa, internal and localdomain, or a name inside one of them.
//
// Parameters:
//   - host: the host name, not an IP address.
//
// Returns:
//   - bool: whether the name is local.
func localName(host string) bool {
	name := strings.ToLower(strings.TrimSuffix(host, "."))
	if !strings.Contains(name, ".") {
		return true
	}

	for _, local := range localNames {
		if name == local || strings.HasSuffix(name, "."+local) {
			return true
		}
	}

	return false
}
