// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package local

import (
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// displayName is what the sidebar calls the local files.
const displayName = "Local"

// NewConnection returns the source of the local files, listed under [source.LocalKey]. One
// catalog of the index browses and searches it. The catalog lists its albums in the orders the
// index supports and fetches the covers the files hold. The files open from their paths. It is
// in search, as the search.local setting is by default. The TUI applies the setting itself.
//
// Parameters:
//   - db: the index.
//
// Returns:
//   - source.Connection: the source.
func NewConnection(db *store.Store) source.Connection {
	catalog := NewCatalog(db, source.LocalKey)

	return source.Connection{
		Open: &Source{}, Seek: nil, Warm: nil, Report: nil, Live: false,
		Browser: catalog, Lists: nil, Searcher: catalog, Link: nil, Art: catalog, Artists: catalog, Tracks: catalog,
		Avail: nil, Refresh: nil, Test: nil, Err: nil, Sorts: AlbumSorts(),
		Key: source.LocalKey, Name: displayName, Kind: source.LocalKey, Host: "",
		Status: source.StatusConnected, InSearch: true, PlaylistsOnly: false,
	}
}
