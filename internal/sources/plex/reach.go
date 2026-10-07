// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// pingTimeout bounds checking one connection.
const pingTimeout = 5 * time.Second

// Connection ranks, best first.
const (
	// rankLocal is a connection on the user's network.
	rankLocal = iota
	// rankSecure is a remote https connection.
	rankSecure
	// rankRemote is any other remote connection.
	rankRemote
	// rankRelay is Plex's bandwidth-limited relay.
	rankRelay
)

// ErrUnreachable is returned by [Reach] when no connection of a server answers.
var ErrUnreachable = errors.New("no address of the Plex server answered")

// Reach checks every connection of a server at once and returns the best one that answers as
// that server: local, then remote https, then other remote, then relay. A faster but worse
// connection does not win.
//
// Parameters:
//   - ctx: bounds the checks.
//   - client: the HTTP client.
//   - clientID: the stable client identifier.
//   - server: the server and its connections.
//
// Returns:
//   - string: the chosen connection's address.
//   - error: [ErrUnreachable].
func Reach(ctx context.Context, client *http.Client, clientID string, server *Resource) (string, error) {
	answered := slices.Repeat([]bool{false}, len(server.Connections))

	var wg sync.WaitGroup

	for i := range server.Connections {
		wg.Go(func() {
			answered[i] = ping(ctx, client, clientID, server, server.Connections[i].URI)
		})
	}

	wg.Wait()

	best, bestRank := "", rankRelay+1

	for i, conn := range server.Connections {
		if rank := rankOf(conn); answered[i] && rank < bestRank {
			best, bestRank = conn.URI, rank
		}
	}

	if best == "" {
		return "", ErrUnreachable
	}

	return best, nil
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

	pms, err := NewServer(client, address, clientID, secrets.New(server.AccessToken))
	if err != nil {
		return false
	}

	machineID, _, err := pms.Identity(ctx)

	return err == nil && (server.ClientIdentifier == "" || machineID == server.ClientIdentifier)
}

// rankOf ranks a connection, lower is better.
//
// Parameters:
//   - conn: the connection.
//
// Returns:
//   - int: the rank.
func rankOf(conn Connection) int {
	switch {
	case bool(conn.Relay):
		return rankRelay
	case bool(conn.Local):
		return rankLocal
	case conn.Protocol == "https":
		return rankSecure
	default:
		return rankRemote
	}
}
