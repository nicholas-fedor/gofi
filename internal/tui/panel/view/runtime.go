// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package view

import (
	"context"
	"fmt"
	"iter"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/components/list"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// Player is the playback controller as the views drive it: the Queue view's keys, and the calls
// that start the queue and add to it.
type Player interface {
	table.QueuePlayer

	// Play replaces the queue with items and plays the one at start.
	Play(ctx context.Context, items []queue.Item, start int) error
	// Add appends items to the queue.
	Add(ctx context.Context, items []queue.Item) error
	// PlayNext adds items to play right after the current entry.
	PlayNext(ctx context.Context, items []queue.Item) error
	// SetShuffle turns shuffle on or off.
	SetShuffle(ctx context.Context, on bool) error
	// RemoveEntries removes the queue entries with ids in one command.
	RemoveEntries(ctx context.Context, ids []uint64) error
}

// Enqueue hands items to a player's queue, as [AddToQueue] and [PlayNext] do, and reports the
// player's refusal.
type Enqueue func(ctx context.Context, player Player, items []queue.Item) error

// FavoriteLister lists the favorites of one source, as the favorites library does. Its calls run
// outside the update loop.
type FavoriteLister interface {
	// From returns one page of the favorites of a kind from the source with key, newest first.
	From(ctx context.Context, kind favorites.Kind, key string, query catalog.ListQuery) (
		catalog.Page[favorites.Favorite], error,
	)
}

// Loader turns a load of what a key acts on into a command that runs outside the update loop.
//
// Its items loads the tracks as queue items, and its act hands them to the player. The command
// reports how both went for the source with key in generation gen, so the outcome sets the
// source's status.
type Loader func(
	key string, gen uint64, items func(ctx context.Context) ([]queue.Item, error),
	act func(ctx context.Context, items []queue.Item) error,
) tea.Cmd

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
	Run ask.Run
	// Call turns a call into a command that runs outside the update loop and reports its failure.
	Call ask.Call
	// Load turns a load of what a key acts on into a command that runs outside the update loop:
	// items loads the tracks as queue items, and act hands them to the player. The command
	// reports how both went for the source with key in generation gen, so the outcome sets the
	// source's status.
	Load Loader
	// State returns the latest playback snapshot.
	State func() *playback.State
	// Gone reports how much of an item its source lets gofi play, or is nil when nothing is known
	// of any item.
	Gone func(key, ref string) catalog.Availability
	// Now returns the time, which a view's relative times count from.
	Now func() time.Time
}

// Marks tells which of the rows a view shows are favorites, as far as the TUI has asked.
type Marks interface {
	// Album reports whether an album is a favorite.
	Album(album *catalog.Album) bool
	// Artist reports whether an artist is a favorite.
	Artist(artist *catalog.Artist) bool
	// Track reports whether a track is a favorite.
	Track(track *catalog.Track) bool
	// Queued reports whether a queue entry's item is a favorite.
	Queued(item *queue.Item) bool
}

// UnfavorMsg asks the TUI to unmark favorites at once, as x does on a row of Favorites or on the
// rows the user picked there. Their marks follow, and a toast says what changed.
type UnfavorMsg struct {
	// Favorites are the favorites.
	Favorites []favorites.Favorite
}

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

// ActiveSources is the source side of the pickers of a tab that lists the active source. Its
// source menu offers the lineup's sources, and a pick or a step asks the TUI for another active
// source.
type ActiveSources struct {
	// Lineup holds the sources and the active one.
	Lineup Catalog
}

// The playback controller is the views' player.
var _ Player = (*playback.Controller)(nil)

// The active sources serve the pickers.
var _ menu.Sources = ActiveSources{Lineup: nil}

// AddToQueue appends items to the queue, as a does.
//
// Parameters:
//   - ctx: bounds the player's call.
//   - player: the player.
//   - items: the items.
//
// Returns:
//   - error: the player's refusal.
func AddToQueue(ctx context.Context, player Player, items []queue.Item) error {
	err := player.Add(ctx, items)
	if err != nil {
		return fmt.Errorf("add: %w", err)
	}

	return nil
}

// PlayNext has items play right after what plays, as a context menu's Play next entry does.
//
// Parameters:
//   - ctx: bounds the player's call.
//   - player: the player.
//   - items: the items.
//
// Returns:
//   - error: the player's refusal.
func PlayNext(ctx context.Context, player Player, items []queue.Item) error {
	err := player.PlayNext(ctx, items)
	if err != nil {
		return fmt.Errorf("play next: %w", err)
	}

	return nil
}

// AlbumPager returns what asks a source for a page of its albums, or of one artist's albums, in
// an order.
//
// Parameters:
//   - browser: the source's browser.
//   - artist: the Ref of the artist, or "" for every album.
//   - order: the order of the albums.
//
// Returns:
//   - list.Pager[catalog.Album]: the pager.
func AlbumPager(browser source.Browser, artist string, order catalog.AlbumSort) list.Pager[catalog.Album] {
	return func(ctx context.Context, offset, limit int) (catalog.Page[catalog.Album], error) {
		page, err := browser.Albums(ctx, catalog.AlbumQuery{Artist: artist, Offset: offset, Limit: limit, Sort: order})
		if err != nil {
			return catalog.Page[catalog.Album]{}, fmt.Errorf("load albums: %w", err)
		}

		return page, nil
	}
}

// AlbumKeys appends the favorites' keys of albums to keys, as [View.Marked] gathers them.
//
// Parameters:
//   - keys: the keys so far.
//   - albums: the albums.
//
// Returns:
//   - []favorites.Key: keys with the albums'.
func AlbumKeys(keys []favorites.Key, albums iter.Seq[catalog.Album]) []favorites.Key {
	for album := range albums {
		keys = append(keys, favorites.AlbumKey(&album))
	}

	return keys
}

// TrackKeys appends the favorites' keys of tracks to keys, as [View.Marked] gathers them.
//
// Parameters:
//   - keys: the keys so far.
//   - tracks: the tracks.
//
// Returns:
//   - []favorites.Key: keys with the tracks'.
func TrackKeys(keys []favorites.Key, tracks iter.Seq[catalog.Track]) []favorites.Key {
	for track := range tracks {
		keys = append(keys, favorites.TrackKey(track.Source, track.Ref))
	}

	return keys
}

// Choices returns the lineup's sources, each as its entry in a source menu draws.
//
// Returns:
//   - []menu.SourceEntry: the sources.
func (a ActiveSources) Choices() []menu.SourceEntry {
	choices := a.Lineup.Choices()
	entries := make([]menu.SourceEntry, 0, len(choices))

	for i := range choices {
		entries = append(entries, sourcecard.MenuEntry(&choices[i]))
	}

	return entries
}

// Choose returns the command that asks the TUI to make a source the active one.
//
// Parameters:
//   - key: the source.
//
// Returns:
//   - tea.Cmd: the command, whose message is an [ActivateSourceMsg].
func (ActiveSources) Choose(key string) tea.Cmd {
	return func() tea.Msg { return ActivateSourceMsg{Key: key, Step: 0} }
}

// Listed returns the key of the active source.
//
// Returns:
//   - string: the key, or "" while there is none.
func (a ActiveSources) Listed() string {
	src, _ := a.Lineup.Active()

	return src.Key
}

// Step returns the command that asks the TUI to make the source by places after the active one
// active.
//
// Parameters:
//   - by: the places, negative for a source before the active one.
//
// Returns:
//   - tea.Cmd: the command, whose message is an [ActivateSourceMsg].
func (ActiveSources) Step(by int) tea.Cmd {
	return func() tea.Msg { return ActivateSourceMsg{Key: "", Step: by} }
}
