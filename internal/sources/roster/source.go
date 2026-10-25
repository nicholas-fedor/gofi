// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package roster

import (
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/search"
)

// Source is one source the TUI browses and searches: the local files, one server or YouTube
// account, or gofi's own playlists.
type Source struct {
	// Browser lists the source's albums. A server's browser keeps its answers in a cache that a
	// refresh of the source empties. A server that could not be connected gets a browser whose
	// every call fails with Err. gofi's own playlists have none.
	Browser sources.Browser
	// Lists lists the source's playlists for the Playlists view, or is nil for a source that keeps
	// none, such as the local files. A server that could not be connected lists them through a
	// browser whose every call fails with Err, so it still shows in the Playlists view.
	Lists sources.PlaylistBrowser
	// Searcher answers the source's searches. A server that could not be connected gets a
	// searcher whose every call fails with Err.
	Searcher search.Searcher
	// Art fetches the covers of the source's albums: the local files' catalog, or the server
	// itself rather than its cached browser. A server that could not be connected has none, so
	// its albums show the art placeholder.
	Art sources.ArtFetcher
	// Err is why the server could not be connected, or nil.
	Err error
	// Key is the key the source is registered under in a [sources.Registry], such as "local" or
	// "navidrome:3".
	Key string
	// Name is what the sidebar calls the source, such as "Local" or "attic".
	Name string
	// Kind is the kind of source, such as "local" or "subsonic".
	Kind string
	// Host is the host name of a server, such as music.home.lan, without its scheme, port, path,
	// user or query, or "" for the local files and a server whose address names none.
	Host string
	// Sorts are the album orders the source lists in, in the sort menu's order. A source that
	// names none lists in [media.SortAdded] only.
	Sorts []media.AlbumSort
	// Status is what the sidebar says about the source.
	Status accounts.Status
	// InSearch reports whether a search of every source asks this one.
	InSearch bool
	// PlaylistsOnly reports whether the source keeps playlists alone, as YouTube and gofi's own
	// playlists do, so the Albums, Artists and Tracks views and their source menus leave it out.
	PlaylistsOnly bool
}
