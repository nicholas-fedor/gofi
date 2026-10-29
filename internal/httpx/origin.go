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
	// host is the origin's host. A request may always reach it, whatever it resolves to.
	host string
	// local reports whether the origin is on the user's own network: a private address, a local
	// name, or a name that resolved to a private address when the origin was reached.
	local atomic.Bool
}

// originKey is the context key of a request's origin.
type originKey struct{}

// ErrPrivateAddress is returned for a request that an address from a public origin led to an
// address on the user's own network, such as a station's redirect to a router's admin page.
var ErrPrivateAddress = errors.New("refused an address on the local network that a public address led to")

// proxyEnv names the variables that name the proxies [http.ProxyFromEnvironment] sends
// requests through, which a request may always reach.
var proxyEnv = []string{"HTTP_PROXY", "http_proxy", "HTTPS_PROXY", "https_proxy"}

// WithOrigin returns a context whose requests may reach the user's own network only when
// rawURL is on it: an address on a private network or the loopback, a local name such as
// nas.local, or a host that resolves to such an address. Requests to rawURL's own host are
// always allowed. A request it leads to elsewhere is refused with [ErrPrivateAddress] when it
// reaches such an address from a public origin. It leads elsewhere by a redirect or because a
// playlist or feed names the address. The check is made on each address dialed, so a name that
// resolves to a private address is caught too. A connection the client already holds to a host
// is reused unchecked.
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

// originDialer returns a dial function that keeps the requests of a context with an origin to
// the addresses [WithOrigin] allows, and dials as dialer does otherwise.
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

// control returns the check made on each address a dial reaches, once its host is resolved.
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
			return ErrPrivateAddress
		}
	}
}

// publicAddr reports whether an address may be on the public internet: not on a private
// network, the loopback, a link-local network or the shared address space, and neither
// unspecified nor multicast.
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
