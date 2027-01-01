// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/cache"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// ServerConn returns the source a fake adds, a music server in search that lists nothing yet,
// browsed through a cache as a server is.
//
// Parameters:
//   - key: the source's key.
//   - name: the source's name.
//   - kind: the source's kind.
//
// Returns:
//   - source.Connection: the source.
func ServerConn(key, name, kind string) source.Connection {
	// A kind that has no driver has no label.
	label := ""

	decl, err := (*Accounts)(nil).Declaration(kind)
	if err == nil {
		label = decl.Label
	}

	conn := source.Connection{
		Open: nil, Seek: nil, Warm: nil, Report: nil, Live: false,
		Browser: nil, Lists: nil, Searcher: nil, Link: nil, Art: nil, Artists: nil, Tracks: nil, Avail: nil, File: nil,
		Editor: nil, Genres: nil, Decades: nil,
		Refresh: nil, Mirror: nil, Stars: nil, Check: nil, Test: nil, ServiceStatus: nil, Err: nil,
		Sorts: catalog.AlbumSorts(), Reversible: nil, ArtistSorts: nil,
		TrackSorts: nil, PlayCount: nil, Lyrics: nil, PlaylistSorts: nil, Key: key, Revision: 0, Since: time.Time{},
		Name:   name,
		Paging: catalog.Paging{Rows: 0, Local: false},
		Kind:   kind, Label: label, Host: "", Status: source.StatusUnchecked, InSearch: true, PlaylistsOnly: false,
	}

	return cache.Wrap(&conn, cache.DefaultTTL, cache.DefaultRows)
}

// Served returns the source the accounts manager lists for a music server account. That is server,
// or a server that could not be built for err.
//
// Parameters:
//   - t: the test.
//   - acct: the account, with no fields that a driver declares.
//   - server: the server, unused when err is set, and asked for its playback source.
//   - err: why the server could not be built, or nil.
//
// Returns:
//   - source.Connection: the source.
func Served(t *testing.T, acct *accounts.Account, server source.Server, err error) source.Connection {
	t.Helper()

	decl, declErr := (*Accounts)(nil).Declaration(acct.Kind)
	require.NoError(t, declErr)

	build := func(map[string]secrets.Secret) (source.Server, error) {
		if err != nil {
			return nil, err
		}

		return server, nil
	}

	return accounts.Serve(t.Context(), acct, decl.Label, nil, nil, build)
}
