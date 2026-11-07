// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// Player is the playback controller as the views drive it.
type Player interface {
	// Play replaces the queue with items and plays the one at start.
	Play(ctx context.Context, items []queue.Item, start int) error
	// Add appends items to the queue.
	Add(ctx context.Context, items []queue.Item) error
	// Jump plays the queue entry with id.
	Jump(ctx context.Context, id uint64) error
	// Remove deletes the queue entry with id.
	Remove(ctx context.Context, id uint64) error
	// Move moves the queue entry with id by offset places in the play order.
	Move(ctx context.Context, id uint64, offset int) error
	// Clear removes every queue entry except the current one.
	Clear(ctx context.Context) error
	// Reshuffle shuffles the entries up next once.
	Reshuffle(ctx context.Context) error
	// SetShuffle turns shuffle on or off.
	SetShuffle(ctx context.Context, on bool) error
}

// FavoriteLister lists the favorites of one source, as the favorites library does. Its calls run
// outside the update loop.
type FavoriteLister interface {
	// From returns one page of the favorites of a kind from the source with key, newest first.
	From(ctx context.Context, kind favorites.Kind, key string, query catalog.ListQuery) (
		catalog.Page[favorites.Favorite], error,
	)
}

// Runtime is what the TUI hands each view to reach outside itself.
type Runtime struct {
	// Ctx is the context the view's requests derive from, which ends as the TUI stops.
	Ctx context.Context //nolint:containedctx // The views start their requests from the TUI's own context.
	// Player receives the playback commands of the view's keys and clicks.
	Player Player
	// Lineup is the sources as the view's tab lists them, or nil for a tab that lists no source.
	Lineup Catalog
	// Favorites lists the favorites a tab's Favorites only lists, or is nil while gofi keeps no
	// favorites.
	Favorites FavoriteLister
	// Run turns work into a command that runs outside the update loop and delivers its message.
	Run func(fn func(ctx context.Context) tea.Msg) tea.Cmd
	// Call turns a call into a command that runs outside the update loop and reports its failure.
	Call func(fn func(ctx context.Context) error) tea.Cmd
	// Load turns a load of what a key acts on into a command that runs outside the update loop:
	// items loads the tracks as queue items, and act hands them to the player. The command
	// reports how both went for the source with key in generation gen, so the outcome sets the
	// source's status.
	Load func(
		key string, gen uint64, items func(ctx context.Context) ([]queue.Item, error),
		act func(ctx context.Context, items []queue.Item) error,
	) tea.Cmd
	// State returns the latest playback snapshot.
	State func() *playback.State
	// Gone reports how much of an item its source lets gofi play, or is nil when nothing is known
	// of any item.
	Gone func(key, ref string) catalog.Availability
	// Now returns the time, which a view's relative times count from.
	Now func() time.Time
}

// The playback controller is the views' player.
var _ Player = (*playback.Controller)(nil)
