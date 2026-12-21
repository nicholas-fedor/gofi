// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package httpx

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"syscall"
)

// startPoint is where a request's address came from, such as a station's stream URL or a podcast
// feed. The addresses it leads to may reach the user's own network only when it does itself. It
// leads to them through redirects or by naming them.
type startPoint struct {
	// host is the origin's host. A request to it is always allowed, whatever address it resolves
	// to.
	host string
	// local reports whether the origin is on the user's own network. Its host is then a private
	// address, a local name, or a name that resolved to a private address when the origin was
	// reached.
	local atomic.Bool
}

// originKey is the context key of a request's origin.
type originKey struct{}

// errPrivateAddress is returned for a request that an address from a public origin led to an
// address on the user's own network, such as a station's redirect to a router's admin page.
var errPrivateAddress = errors.New("refused an address on the local network that a public address led to")

// proxyEnv names the variables that name the proxies [http.ProxyFromEnvironment] sends requests
// through, which a request may always reach.
var proxyEnv = []string{"HTTP_PROXY", "http_proxy", "HTTPS_PROXY", "https_proxy"}

var (
	// localNames are the host names that resolve on the user's own network by convention, along
	// with the domains whose names do:
	//   - localhost and its subdomains (RFC 6761).
	//   - mDNS names (RFC 6762).
	//   - the home network domain (RFC 8375).
	//   - the private-use internal domain.
	//   - the "lan" and "localdomain" names home routers hand out.
	localNames = []string{"localhost", "local", "lan", "home.arpa", "internal", "localdomain"}
	// sharedSpace is the shared address space of RFC 6598, 100.64.0.0/10, where Tailscale gives
	// each device its IPv4 address.
	sharedSpace = netip.MustParsePrefix("100.64.0.0/10")
)

// WithOrigin returns a context whose requests may reach the user's own network only when the
// address they start from is on it.
//
// Such an address is on a private network or the loopback, is a local name such as nas.local, or
// has a host that resolves to such an address.
//
// Requests to the starting address's own host are always allowed. A request that the starting
// address leads to elsewhere is refused when it reaches such an address from a public origin. It
// leads elsewhere by a redirect or because a playlist or feed names the address.
//
// The check is made on each address dialed, so a name that resolves to a private address is caught
// too. A connection the client already has open to a host is reused unchecked.
//
// Parameters:
//   - ctx: the requests' context.
//   - rawURL: the address the requests start from.
//
// Returns:
//   - [context.Context]: the context, or ctx when rawURL does not parse.
func WithOrigin(ctx context.Context, rawURL string) context.Context {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Hostname() == "" {
		return ctx
	}

	host := strings.ToLower(parsed.Hostname())
	from := &startPoint{host: host, local: atomic.Bool{}}

	_, notAddr := netip.ParseAddr(host)
	from.local.Store(PrivateIP(host) || (notAddr != nil && localName(host)))

	return context.WithValue(ctx, originKey{}, from)
}

// WithPublicOrigin returns a context whose requests to the user's own network are refused. It is
// for an address a public listing named, such as a station's logo that radio-browser.info lists.
//
// Parameters:
//   - ctx: the requests' context.
//
// Returns:
//   - [context.Context]: the context.
func WithPublicOrigin(ctx context.Context) context.Context {
	return context.WithValue(ctx, originKey{}, &startPoint{host: "", local: atomic.Bool{}})
}

// originDialer returns a dial function that keeps the requests of a context with an origin to the
// addresses [WithOrigin] allows, and dials as dialer does otherwise.
//
// Parameters:
//   - dialer: the dialer.
//
// Returns:
//   - func(context.Context, string, string) (net.Conn, error): the dial function.
func originDialer(dialer *net.Dialer) func(ctx context.Context, network, address string) (net.Conn, error) {
	proxies := proxyHosts()

	return func(ctx context.Context, network, address string) (net.Conn, error) {
		from, ok := ctx.Value(originKey{}).(*startPoint)
		if !ok {
			return dialer.DialContext(ctx, network, address)
		}

		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return dialer.DialContext(ctx, network, address)
		}

		host = strings.ToLower(host)

		guarded := *dialer

		guarded.Control = from.control(host == from.host, proxies[host])

		return guarded.DialContext(ctx, network, address)
	}
}

// control returns the check made on each address a dial connects to, once its host is resolved.
//
// Parameters:
//   - toOrigin: whether the dial is to the origin's own host, which records whether the origin
//     is on the user's network.
//   - toProxy: whether the dial is to a proxy the environment names, which is always allowed.
//
// Returns:
//   - func(string, string, [syscall.RawConn]) error: the check.
func (o *startPoint) control(toOrigin, toProxy bool) func(network, address string, conn syscall.RawConn) error {
	return func(_, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return fmt.Errorf("dial %s: %w", address, err)
		}

		addr, err := netip.ParseAddr(host)
		if err != nil {
			return fmt.Errorf("dial %s: %w", address, err)
		}

		private := !publicAddr(addr)

		switch {
		case toOrigin:
			if private {
				o.local.Store(true)
			}

			return nil
		case toProxy, !private, o.local.Load():
			return nil
		default:
			return errPrivateAddress
		}
	}
}

// publicAddr reports whether an address may be on the public internet. It is false for private networks,
// the loopback, link-local networks, the shared address space, and unspecified and multicast
// addresses.
//
// Parameters:
//   - addr: the address.
//
// Returns:
//   - bool: whether the address may be public.
func publicAddr(addr netip.Addr) bool {
	addr = addr.Unmap()

	return !PrivateIP(addr.String()) && !addr.IsUnspecified() && !addr.IsMulticast() &&
		!addr.IsLinkLocalMulticast() && !addr.IsInterfaceLocalMulticast()
}

// proxyHosts returns the hosts of the proxies the environment names.
//
// Returns:
//   - map[string]bool: the hosts, in lower case.
func proxyHosts() map[string]bool {
	hosts := map[string]bool{}

	for _, name := range proxyEnv {
		raw := os.Getenv(name)
		if raw == "" {
			continue
		}

		if !strings.Contains(raw, "://") {
			raw = "http://" + raw
		}

		parsed, err := url.Parse(raw)
		if err == nil && parsed.Hostname() != "" {
			hosts[strings.ToLower(parsed.Hostname())] = true
		}
	}

	return hosts
}

// PrivateIP reports whether host is an IP address on a private network (RFC 1918 or RFC 4193), a
// loopback address, a link-local one, or one in the shared address space 100.64.0.0/10 (RFC 6598).
//
// Tailscale gives its devices addresses there and in RFC 4193's fd7a:115c:a1e0::/48. Its WireGuard
// tunnels encrypt the traffic between them, so plain http to such an address does not cross the
// network in the clear. A host name is never private here, because it could resolve to any address.
//
// Parameters:
//   - host: the host, such as 192.168.1.5 or fe80::1%eth0.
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
// credentials would cross networks the user does not control unencrypted.
//
// It is false for an http URL whose host is an address [PrivateIP] accepts, such as a Tailscale
// address. It is false too for a host that resolves on the user's own network by convention, such
// as nas.local, music.home.lan, or a name without a dot. It is also false for an https URL and for
// one that does not parse.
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

// localName reports whether a host name resolves on the user's own network by convention. One such
// name has no dot, so only a local resolver answers it. Another is one of "localhost", "local",
// "lan", "home.arpa", "internal", and "localdomain", or a name inside one of them.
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
