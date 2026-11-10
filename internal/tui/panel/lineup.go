// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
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
	Choices() []sourcelist.Choice
}
