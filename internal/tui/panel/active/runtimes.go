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
	// Articles returns the articles names sort without.
	Articles func() catalog.Articles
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
	// deps is what the views reach outside themselves through.
	deps RuntimeDeps
}

// NewRuntimes returns the runtimes of the views.
//
// Parameters:
//   - deps: what the views reach outside themselves through, where Articles of nil means the default
//     list.
//
// Returns:
//   - *Runtimes: the runtimes.
func NewRuntimes(deps *RuntimeDeps) *Runtimes {
	held := *deps
	if held.Articles == nil {
		held.Articles = catalog.DefaultArticles
	}

	return &Runtimes{deps: held}
}

// For returns what a tab's view reaches outside itself through with the tab's lineup, which counts
// what the tab lists and logs the failures of its calls under the tab's title.
//
// Parameters:
//   - count: what the tab counts of each source.
//   - title: the tab's title.
//
// Returns:
//   - *view.Runtime: the runtime.
func (r *Runtimes) For(count sourcelist.CountKind, title string) *view.Runtime {
	rt := r.Plain()

	rt.Lineup = r.deps.Sources.ForTab(count, r.deps.Log, title)

	return rt
}

// Plain returns what a view reaches outside itself through, but for the lineup:
//   - the TUI's context.
//   - the player.
//   - the work, calls, and loads.
//   - the playback state.
//   - the favorites while gofi keeps them.
//   - the items that cannot play.
//   - the clock.
//
// Returns:
//   - *view.Runtime: the runtime, with no lineup.
func (r *Runtimes) Plain() *view.Runtime {
	return &view.Runtime{
		Ctx:       r.deps.Ctx,
		Run:       r.deps.Run,
		Player:    r.deps.Player,
		Lineup:    nil,
		Favorites: r.deps.Favorites,
		Articles:  r.deps.Articles,
		Call:      r.deps.Call,
		Load:      loadItems(r.deps.Run),
		State:     r.deps.State,
		Gone:      r.deps.Gone,
		Now:       r.deps.Now,
	}
}
