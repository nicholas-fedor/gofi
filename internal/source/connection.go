// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// Connection is one source as the player browses and searches it: the local files, one account
// of a server or service, or gofi's own playlists. Each capability field is nil when the source
// lacks the capability, so a consumer checks the field and never asks the source what it is.
type Connection struct {
	// Player plays the source's items, as the [Registry] holds it under Key. It is the zero
	// Player for a source that could not be built. It is also the zero Player for gofi's own
	// playlists, whose entries play through the sources they come from.
	Player

	// Browser lists the source's albums. A server's browser keeps its answers in a cache that a
	// refresh of the source empties. A server that could not be connected gets a browser whose
	// every call fails with Err. gofi's own playlists have none.
	Browser Browser
	// Artists lists the source's artists, or is nil for a source that cannot.
	Artists ArtistBrowser
	// Tracks lists every track of the source, or is nil for a source that cannot, such as a
	// plain Subsonic server.
	Tracks TrackBrowser
	// Lists lists the source's playlists for the Playlists view, or is nil for a source that keeps
	// none, such as the local files. A server that could not be connected lists them through a
	// browser whose every call fails with Err, so it still shows in the Playlists view.
	Lists PlaylistBrowser
	// Searcher answers the source's searches. A server that could not be connected gets a
	// searcher whose every call fails with Err.
	Searcher Searcher
	// Link reads the links the user names, such as YouTube videos, or is nil for a source that
	// reads none.
	Link Linker
	// Art fetches the covers of the source's albums: the local files' catalog, or the server
	// itself rather than its cached browser. A server that could not be connected has none, so
	// its albums show the art placeholder.
	Art ArtFetcher
	// Avail tells how much of each listed track the source lets gofi play, or is nil for a
	// source whose listed tracks all play in full.
	Avail AvailabilityChecker
	// Refresh drops every answer kept for the source, so its next listings ask it again. It is
	// nil for a source whose answers are not kept.
	Refresh func()
	// Test checks the source with what it was built with. It sends one request and reads no
	// credentials, then says what the check read of the account. Test is nil for a source with
	// nothing to check, such as the local files or a server that could not be built.
	Test func(ctx context.Context) (Tested, error)
	// Err is why the server could not be connected, or nil.
	Err error
	// Key is the key the source is registered under in a [Registry], such as "local" or
	// "subsonic:3".
	Key string
	// Name is what the sidebar calls the source, such as "Local" or "attic".
	Name string
	// Kind is the kind of source, such as "local" or "subsonic".
	Kind string
	// Label names the source's kind, such as Jellyfin, as its driver declares it, or as gofi
	// names its built-in sources, such as [LocalLabel]. It is "" for a kind no driver declares.
	Label string
	// Host is the host name of a server, such as music.home.lan, without its scheme, port, path,
	// user or query. It is "" for the local files and a server whose address names none.
	Host string
	// Sorts are the album orders the source lists in, in the sort menu's order. A source that
	// names none lists in [catalog.SortAdded] only.
	Sorts []catalog.AlbumSort
	// Status is what the sidebar says about the source.
	Status Status
	// InSearch reports whether a search of every source asks this one.
	InSearch bool
	// PlaylistsOnly reports whether the source keeps playlists alone, as YouTube and gofi's own
	// playlists do. The Albums, Artists and Tracks views and their source menus leave it out.
	PlaylistsOnly bool
}

// Tested is what a source's test read of its account, for its card. A source whose test reads
// nothing of the account, such as a music server, gives the zero Tested.
type Tested struct {
	// User is the account's user name on the service, or "".
	User string
	// Playlists is how many playlists the source lists, or 0 when the test did not count them.
	Playlists int
	// Counted reports whether the test counted the playlists, so Playlists holds a count.
	Counted bool
}
