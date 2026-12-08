// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tv

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/plex/pms"
)

// pingTimeout bounds checking one connection.
const pingTimeout = 5 * time.Second

// Connection ranks, best first.
const (
	// rankLocal is an https connection on the server's network, such as a plex.direct address
	// whose certificate the server holds.
	rankLocal = iota
	// rankSecure is a remote https connection.
	rankSecure
	// rankRelay is Plex's bandwidth-limited relay. It is https, so it comes before every plain
	// http connection.
	rankRelay
	// rankPlain is an http connection to a private, loopback or link-local IP address. It is for
	// a server that allows insecure connections, as Plex's own clients fall back to with Secure
	// connections set to Preferred.
	rankPlain
	// rankNever is a connection gofi never sends the token to: plain http to a public address
	// or a host name, plain http to a server that requires https, or an address that is not http
	// or https.
	rankNever
)

// ErrUnreachable is returned when no connection of a server answers.
var ErrUnreachable = errors.New("no address of the Plex server answered")

// bestAddress checks at once every connection of a server that its token may be sent over. It
// returns the best one that answers as that server. The order is local https, then remote https,
// then the https relay, then plain http on a private network. A faster but worse connection does
// not win. Plain http to a public address is never tried, because the token would cross the
// internet unencrypted.
//
// Parameters:
//   - ctx: bounds the checks.
//   - client: the HTTP client.
//   - clientID: the stable client identifier.
//   - server: the server and its connections.
//
// Returns:
//   - string: the chosen connection's address.
//   - error: [ErrUnreachable], joined with [pms.ErrInsecure] when plain http connections were left
//     out.
func bestAddress(ctx context.Context, client *http.Client, clientID string, server *Resource) (string, error) {
	tried := candidates(server)
	answered := slices.Repeat([]bool{false}, len(tried))

	var wg sync.WaitGroup

	for i := range tried {
		wg.Go(func() {
			answered[i] = ping(ctx, client, clientID, server, tried[i].URI)
		})
	}

	wg.Wait()

	for i := range tried {
		if answered[i] {
			return tried[i].URI, nil
		}
	}

	if slices.ContainsFunc(server.Connections, func(conn Connection) bool { return refused(server, &conn) }) {
		return "", fmt.Errorf("%w: %w", ErrUnreachable, pms.ErrInsecure)
	}

	return "", ErrUnreachable
}

// candidates returns the connections of a server that its token may be sent over, best first.
// Within a rank, they keep the order plex.tv listed them in.
//
// Parameters:
//   - server: the server and its connections.
//
// Returns:
//   - []Connection: the connections to try.
func candidates(server *Resource) []Connection {
	tried := make([]Connection, 0, len(server.Connections))

	for _, conn := range server.Connections {
		if rankOf(server, &conn) != rankNever {
			tried = append(tried, conn)
		}
	}

	slices.SortStableFunc(tried, func(a, b Connection) int {
		return cmp.Compare(rankOf(server, &a), rankOf(server, &b))
	})

	return tried
}

// ping reports whether address answers as the server.
//
// Parameters:
//   - ctx: the parent context.
//   - client: the HTTP client.
//   - clientID: the stable client identifier.
//   - server: the server expected at address.
//   - address: the connection's address.
//
// Returns:
//   - bool: whether the server answered with its own machine identifier.
func ping(ctx context.Context, client *http.Client, clientID string, server *Resource, address string) bool {
	ctx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()

	media, err := pms.NewMediaServer(client, address, clientID, secrets.New(server.AccessToken))
	if err != nil {
		return false
	}

	machineID, _, err := media.Identity(ctx)

	return err == nil && (server.ClientIdentifier == "" || machineID == server.ClientIdentifier)
}

// refused reports whether a connection is plain http that gofi does not send the token to.
//
// Parameters:
//   - server: the server.
//   - conn: the connection.
//
// Returns:
//   - bool: whether the connection is http and the token is never sent to it.
func refused(server *Resource, conn *Connection) bool {
	address, err := url.Parse(conn.URI)

	return err == nil && address.Scheme == pms.SchemeHTTP && rankOf(server, conn) == rankNever
}

// rankOf ranks a connection by the scheme and host of its address. Lower is better.
//
// Parameters:
//   - server: the server, whose setting decides whether plain http is allowed at all.
//   - conn: the connection.
//
// Returns:
//   - int: the rank, the worst for a connection the token may not travel to.
func rankOf(server *Resource, conn *Connection) int {
	address, err := url.Parse(conn.URI)
	if err != nil || address.Hostname() == "" {
		return rankNever
	}

	switch address.Scheme {
	case pms.SchemeHTTPS:
		return secureRank(conn)
	case pms.SchemeHTTP:
		return plainRank(server, conn, address.Hostname())
	default:
		return rankNever
	}
}

// secureRank ranks an https connection: on the server's network first, then remote, then the
// relay.
//
// Parameters:
//   - conn: the connection.
//
// Returns:
//   - int: the rank.
func secureRank(conn *Connection) int {
	switch {
	case bool(conn.Relay):
		return rankRelay
	case bool(conn.Local):
		return rankLocal
	default:
		return rankSecure
	}
}

// plainRank ranks a plain http connection. The token may be sent over one only to a private,
// loopback or link-local IP address of a server that allows insecure connections. It is never
// sent over plain http through the relay.
//
// Parameters:
//   - server: the server.
//   - conn: the connection.
//   - host: the host of the connection's address.
//
// Returns:
//   - int: the rank of plain http to a private address, or the worst rank, for a connection the
//     token may not travel to.
func plainRank(server *Resource, conn *Connection, host string) int {
	if bool(conn.Relay) || bool(server.HTTPSRequired) || !httpx.PrivateIP(host) {
		return rankNever
	}

	return rankPlain
}
