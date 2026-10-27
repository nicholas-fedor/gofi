// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"
	"fmt"
	"net/url"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/cache"
)

// Serve builds the source of a music server account through build, from its stored credentials,
// and the player that plays it, as [Kind.Connect] returns them. A server that was built browses
// and lists its playlists through a cache, searches and fetches its covers live, and its status
// waits for its first call. A server whose credentials cannot be read or that build refuses fails
// every listing and search with the reason, has no covers and no player, and its status says
// why. Either way it is in search as the account says, offers the album orders every server
// supports, and names the host of its address.
//
// Parameters:
//   - ctx: bounds the credential reads.
//   - acct: the account.
//   - creds: the secrets store.
//   - build: builds the server from the stored credential fields, without contacting it.
//
// Returns:
//   - source.Connection: the source, whose Err matches [source.ErrSignIn] when signing in again
//     fixes it.
//   - source.Player: the server's playback source, or the zero Player when it was not built.
func Serve(
	ctx context.Context, acct *Account, creds secrets.Store,
	build func(stored map[string]secrets.Secret) (source.Server, error),
) (source.Connection, source.Player) {
	stored, err := Credentials(ctx, creds, acct)
	if err != nil {
		return served(acct, nil, err)
	}

	server, err := build(stored)

	return served(acct, server, err)
}

// served returns the source of a music server account and the player that plays it, as [Serve]
// describes them.
//
// Parameters:
//   - acct: the account.
//   - server: the server, unused when err is set.
//   - err: why the server could not be built, or nil.
//
// Returns:
//   - source.Connection: the source, whose Err matches [source.ErrSignIn] when signing in again
//     fixes it.
//   - source.Player: the server's playback source, or the zero Player when err is set.
func served(acct *Account, server source.Server, err error) (source.Connection, source.Player) {
	conn := source.Connection{
		Browser: nil, Lists: nil, Searcher: nil, Art: nil, Artists: nil, Tracks: nil, Warm: nil, Avail: nil,
		Refresh: nil, Err: nil, Sorts: media.AlbumSorts(),
		Key: acct.Key(), Name: acct.Name, Kind: acct.Kind, Host: serverHost(acct.URL),
		Status: source.StatusUnchecked, InSearch: acct.InSearch, PlaylistsOnly: false,
	}

	if err != nil {
		conn.Err = fmt.Errorf("connect %s: %w", acct.Name, err)

		down := source.Unreachable{Err: conn.Err}

		conn.Browser, conn.Lists, conn.Searcher, conn.Status = down, down, down, source.StatusOf(conn.Err)

		return conn, source.Player{Open: nil, Seek: nil, Warm: nil, Report: nil}
	}

	conn.Browser, conn.Artists, conn.Tracks, conn.Lists = server, server, server, server
	conn.Searcher, conn.Art = server, server

	player := server.Source()

	return cache.Wrap(&conn, cache.DefaultTTL, cache.DefaultSize),
		source.Player{Open: player, Seek: player, Warm: nil, Report: server}
}

// serverHost returns the host name of a server's address, such as music.home.lan for
// https://nick@music.home.lan:4533/rest?u=nick. The scheme, user, port, path and query never
// show, because a token or a password can hide in them.
//
// Parameters:
//   - address: the server's address, as its account keeps it.
//
// Returns:
//   - string: the host name, or "" when the address does not parse or names no host.
func serverHost(address string) string {
	parsed, err := url.Parse(address)
	if err != nil {
		return ""
	}

	return parsed.Hostname()
}
