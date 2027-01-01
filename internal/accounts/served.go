// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"
	"fmt"
	"net/url"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/accounts/cache"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// serverPageRows is how many rows a page of a server's listing holds, which is the most a Subsonic
// server lists in one getAlbumList2 call.
const serverPageRows = 500

// Serve builds the source of a music server account and the player that plays it.
//
// It builds the server through build from the stored credentials. A server that was built browses
// and lists its playlists through a cache, changes its playlists, and names itself as the server
// whose listings gofi copies. It searches and fetches its covers live, and its status waits for its first call.
//
// A server whose credentials cannot be read, or that build refuses, fails every listing and search
// with the reason. It has no covers and no player, and its status says why.
//
// Either way the source is in search as the account says. It offers the album orders every server
// supports and the playlist orders its kind lists in, and names the host of its address.
//
// Parameters:
//   - ctx: bounds the credential reads.
//   - acct: the account.
//   - label: the label the account's kind declares, such as Jellyfin, which a source named after
//     its kind shows.
//   - lists: the playlist orders of the server in menu order, its default first.
//   - creds: the secrets store.
//   - build: builds the server from the stored credential fields, without contacting it.
//
// Returns:
//   - source.Connection: the source with the server's player, or with the zero Player and an Err
//     that matches [source.ErrSignIn] when signing in again fixes it.
func Serve(
	ctx context.Context, acct *Account, label string, lists []catalog.PlaylistSort, creds secrets.Store,
	build func(stored map[string]secrets.Secret) (source.Server, error),
) source.Connection {
	stored, err := credentials(ctx, creds, acct)
	if err != nil {
		return Served(acct, label, lists, nil, err)
	}

	server, err := build(stored)

	return Served(acct, label, lists, server, err)
}

// Served returns the source of a music server account and the player that plays it, as [Serve]
// describes them.
//
// Parameters:
//   - acct: the account.
//   - label: the label the account's kind declares, or "" for a kind without a declaration.
//   - lists: the playlist orders of the server in menu order, its default first, or nil for a kind
//     without a declaration.
//   - server: the server, unused when err is set.
//   - err: why the server could not be built, or nil.
//
// Returns:
//   - source.Connection: the source with the server's player, or with the zero Player and an Err
//     that matches [source.ErrSignIn] when signing in again fixes it.
func Served(
	acct *Account, label string, lists []catalog.PlaylistSort, server source.Server, err error,
) source.Connection {
	conn := source.Connection{
		Open: nil, Seek: nil, Warm: nil, Report: nil, Live: false, Editor: nil,
		Browser: nil, Lists: nil, Searcher: nil, Link: nil, Art: nil, Artists: nil, Tracks: nil, Avail: nil, File: nil,
		PlayCount: nil, Lyrics: nil, Genres: nil, Decades: nil, Refresh: nil, Mirror: nil, Stars: nil,
		Check: nil, Test: nil, ServiceStatus: nil, Err: nil,
		Sorts: catalog.AlbumSorts(), Reversible: nil, ArtistSorts: nil, TrackSorts: nil,
		PlaylistSorts: slices.Clone(lists), Key: acct.Key(), Revision: acct.Revision, Since: acct.Since,
		Paging: catalog.Paging{Rows: serverPageRows, Local: false},
		Name:   acct.DisplayName(label), Kind: acct.Kind, Label: label, Host: serverHost(acct.URL),
		Status: source.StatusUnchecked, InSearch: acct.InSearch,
		PlaylistsOnly: false,
	}

	if err != nil {
		conn.Err = fmt.Errorf("connect %s: %w", acct.Name, err)

		down := source.Unreachable{Err: conn.Err}

		conn.Browser, conn.Artists, conn.Tracks, conn.Lists, conn.Searcher = down, down, down, down, down
		conn.Status = source.StatusOf(conn.Err)

		return conn
	}

	shelves := server.Shelves()

	conn.Browser, conn.Artists, conn.Tracks, conn.Lists, conn.Editor = server, server, server, server, server
	conn.Searcher, conn.Art, conn.PlayCount, conn.Lyrics = server, server, server.PlayCount, server.Lyrics
	conn.Genres, conn.Decades = shelves.Genres, shelves.Decades

	orders := server.Orders()

	conn.Reversible, conn.ArtistSorts, conn.TrackSorts = orders.Reversible, orders.Artists, orders.Tracks

	check := func(ctx context.Context) error {
		_, err := server.Describe(ctx)

		return err //nolint:wrapcheck // The server's errors say what failed.
	}

	conn.Check = check
	conn.Test = func(ctx context.Context) (source.Tested, error) {
		return source.Tested{Limits: nil, User: "", Playlists: 0, Counted: false}, check(ctx)
	}

	conn.Refresh, conn.Mirror, conn.Stars = server.Forget, server, server.Stars()

	player := server.Source()

	conn.Player = source.Player{Open: player, Seek: player, Warm: nil, Report: server, Live: false}

	return cache.Wrap(&conn, cache.DefaultTTL, cache.DefaultRows)
}

// serverHost returns the host name of a server's address, such as music.home.lan for
// https://nick@music.home.lan:4533/rest?u=nick. The scheme, user, port, path, and query never show,
// because a token or a password can hide in them.
//
// Parameters:
//   - address: the server's address.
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
