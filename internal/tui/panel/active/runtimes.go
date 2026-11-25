// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package active

import (
	"context"
	"time"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// RuntimeDeps is what [Runtimes] hands each view.
type RuntimeDeps struct {
	// Ctx is the TUI's context, which the views' requests derive from.
	Ctx context.Context //nolint:containedctx // The views start their requests from the TUI's own context.
	// Player receives the views' playback commands.
	Player view.Player
	// Favorites lists the favorites, or is nil while gofi keeps none.
	Favorites view.FavoriteLister
	// Run turns work into a command that runs outside the update loop.
	Run ask.Run
	// Call turns a controller call into a command that reports its failure.
	Call ask.Call
	// State returns the latest playback snapshot.
	State func() *playback.State
	// Gone reports how much of an item its source lets gofi play.
	Gone func(key, ref string) catalog.Availability
	// Now reads the clock.
	Now func() time.Time
	// Sources are the TUI's sources, which each tab lists from.
	Sources *Sources
	// Log receives the failures of each tab's calls.
	Log *zerolog.Logger
}

// Runtimes hands each view what it reaches outside itself through.
type Runtimes struct {
	// ctx is the TUI's context.
	ctx context.Context //nolint:containedctx // The views start their requests from the TUI's own context.
	// player receives the views' playback commands.
	player view.Player
	// favorites lists the favorites, or is nil.
	favorites view.FavoriteLister
	// run turns work into a command that runs outside the update loop.
	run ask.Run
	// call turns a controller call into a command.
	call ask.Call
	// state returns the latest playback snapshot.
	state func() *playback.State
	// gone reports how much of an item its source lets gofi play.
	gone func(key, ref string) catalog.Availability
	// now reads the clock.
	now func() time.Time
	// sources are the TUI's sources.
	sources *Sources
	// log receives the failures of each tab's calls.
	log *zerolog.Logger
}

// NewRuntimes returns the runtimes of the views.
//
// Parameters:
//   - deps: what the views reach outside themselves through.
//
// Returns:
//   - *Runtimes: the runtimes.
func NewRuntimes(deps *RuntimeDeps) *Runtimes {
	return &Runtimes{
		ctx: deps.Ctx, player: deps.Player, favorites: deps.Favorites, run: deps.Run, call: deps.Call,
		state: deps.State, gone: deps.Gone, now: deps.Now, sources: deps.Sources, log: deps.Log,
	}
}

// For returns what a tab's view reaches outside itself through, as [Runtimes.Plain] gives it,
// with the tab's lineup, which counts what the tab lists and logs the failures of its calls under
// the tab's title.
//
// Parameters:
//   - count: what the tab counts of each source.
//   - title: the tab's title.
//
// Returns:
//   - *view.Runtime: the runtime.
func (r *Runtimes) For(count sourcelist.CountKind, title string) *view.Runtime {
	rt := r.Plain()

	rt.Lineup = r.sources.ForTab(count, r.log, title)

	return rt
}

// Plain returns what a view reaches outside itself through, but for the lineup: the TUI's
// context, the player, the work, calls and loads, the playback state, the favorites while gofi
// keeps them, which items cannot play, and the clock.
//
// Returns:
//   - *view.Runtime: the runtime, with no lineup.
func (r *Runtimes) Plain() *view.Runtime {
	return &view.Runtime{
		Ctx:       r.ctx,
		Run:       r.run,
		Player:    r.player,
		Lineup:    nil,
		Favorites: r.favorites,
		Call:      r.call,
		Load:      loadItems(r.run),
		State:     r.state,
		Gone:      r.gone,
		Now:       r.now,
	}
}
