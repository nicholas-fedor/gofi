// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// Lineup is the TUI's sources as a view lists from them: the generation of the requests made
// for the active source, and the outcome of each call. A source switch or a refresh starts a new
// generation, and an answer from an old one is stale. Only the update loop calls it.
type Lineup interface {
	// Generation returns the current generation's context and number. The context ends when
	// the next generation starts. Answers carry the number so stale ones can be dropped.
	Generation() (context.Context, uint64)
	// Report sets the status of the source with key from the outcome of a call made for it in
	// generation gen. The outcome of a call from an old generation or of a canceled call says
	// nothing about the source and is dropped.
	Report(gen uint64, key string, err error)
}

// CountingLineup is the lineup as a view that counts what it lists uses it, such as the Albums
// view, whose counts the sidebar shows.
type CountingLineup interface {
	Lineup

	// Tallied records how many of what the view lists the source with key holds, once a
	// listing has told.
	Tallied(key string, total int)
}

// Catalog is the lineup as a tab that lists the active source reads it: the active source, the
// sources its source menu offers, and the generations, outcomes and tallies of its calls. The
// TUI hands each such tab its own Catalog, which tallies what that tab lists.
type Catalog interface {
	CountingLineup

	// Active returns the active source, which the tabs that list a source list.
	Active() (source.Connection, bool)
	// Bump starts a new generation, which cancels the requests of the current one, as a tab's
	// new order does.
	Bump()
	// Choices returns the sources a source menu offers, in the lineup's order, each with how
	// many albums it holds as far as gofi has counted.
	Choices() []Choice
}

// Choice is one source as the source menu and the sidebar list it.
type Choice struct {
	// Key is the key of the source, such as "local" or "subsonic:3".
	Key string
	// Name is the display name of the source.
	Name string
	// Host is the host name of a server, such as music.home.lan, or "" for the local files.
	Host string
	// Count is what the entry shows the source lists. In the sidebar, it is how many of the kind
	// the open view counts. In the source menu, it is how many albums, or how many playlists in
	// the Playlists view's menu. It is 0 while it is not known.
	Count int
	// Status is what the last call said about the source.
	Status source.Status
	// Counted reports whether Count is known.
	Counted bool
}
