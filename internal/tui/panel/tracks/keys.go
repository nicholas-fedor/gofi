// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tracks

import (
	"context"
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// sorts is the sort side of the Tracks view's pickers. Its menu offers the orders the active
// source offers, or by artist alone.
type sorts struct {
	// state is the view.
	state *State
}

// favoritesToggle is the Favorites only filter of the Tracks view's top border.
type favoritesToggle struct {
	// state is the view.
	state *State
}

// playLimit is the most tracks enter queues: the track under the cursor and the loaded tracks
// after it, as many as a page holds.
const playLimit = catalog.DefaultPageSize

// The Tracks view's orders serve its pickers.
var _ menu.Sorts = sorts{state: nil}

// The Tracks view's Favorites only serves its pickers.
var _ menu.Favorites = favoritesToggle{state: nil}

// Key acts on a key press. While a menu of the panel's pickers shows, the menu takes every key
// but the quit keys. Otherwise:
//   - [ and ] ask the TUI to make the source before or after the active one active.
//   - ctrl+s opens the source menu, and ctrl+o opens the sort menu while gofi keeps favorites.
//   - enter plays the tracks the user picked, or those from the cursor on, up to a page of them.
//   - a adds the tracks the user picked to the queue, or the track under the cursor, and A adds
//     the album of the track under the cursor.
//   - t picks the track under the cursor or drops it, shift+up and shift+down pick a range, and
//     esc drops every track picked.
//   - the list keys move the cursor.
//
// A key the view binds first follows a new active source or generation, and is taken to start
// the new listing. The view leaves every other key to the TUI.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the view took the key.
func (s *State) Key(key, _ string) (tea.Cmd, bool) {
	if s.Menu() {
		return s.pickers.Key(key)
	}

	if cmd, ok := s.pickers.Key(key); ok {
		return cmd, true
	}

	if !s.binds(key) {
		return nil, false
	}

	if s.sync() {
		return s.load(), true
	}

	if s.list.SelectKey(key) {
		return s.load(), true
	}

	switch key {
	case keymap.Enter:
		return s.play(), true
	case keymap.Add:
		return s.enqueue(view.AddToQueue), true
	case keymap.AddAlbum, keymap.AddAlbumShift:
		return s.addAlbum(), true
	default:
		s.list.Move(key)

		return s.load(), true
	}
}

// InUse returns the entry the view lists in: the order in use.
//
// Returns:
//   - int: the entry.
func (o sorts) InUse() int {
	return max(slices.Index(o.state.order.Menu(), o.state.order.InUse()), 0)
}

// Names returns the sort menu's entries: the orders.
//
// Returns:
//   - []string: the entries, or nil while the menu would offer the order in use alone.
func (o sorts) Names() []string {
	orders := o.state.order.Menu()
	if len(orders) <= 1 {
		return nil
	}

	names := make([]string, 0, len(orders))
	for _, order := range orders {
		names = append(names, caption.TrackSortName(order))
	}

	return names
}

// Rule returns the entry a rule shows above: none, since the menu lists orders alone.
//
// Returns:
//   - int: 0.
func (sorts) Rule() int {
	return 0
}

// Sort lists the tracks in the order chosen.
//
// Parameters:
//   - at: the entry chosen.
//
// Returns:
//   - tea.Cmd: the commands for the first pages, or nil when the order stays the same.
func (o sorts) Sort(at int) tea.Cmd {
	orders := o.state.order.Menu()
	if at >= len(orders) {
		return nil
	}

	return o.state.sortBy(orders[at])
}

// Offered reports whether the view offers Favorites only, as it does while gofi keeps favorites.
//
// Returns:
//   - bool: whether it does.
func (f favoritesToggle) Offered() bool {
	return f.state.rt.Favorites != nil
}

// On reports whether the view lists the source's favorite tracks alone.
//
// Returns:
//   - bool: whether it does.
func (f favoritesToggle) On() bool {
	return f.state.favorites
}

// Toggle turns Favorites only on or off.
//
// Returns:
//   - tea.Cmd: the commands for the first pages, or nil while gofi keeps no favorites.
func (f favoritesToggle) Toggle() tea.Cmd {
	return f.state.toggleFavorites()
}

// enqueue hands the tracks the user picked to the queue, or the track under the cursor, as a and
// Play next do.
//
// Parameters:
//   - act: how the tracks join the queue.
//
// Returns:
//   - tea.Cmd: the player's call, or nil when nothing is picked and the cursor is on no loaded
//     track.
func (s *State) enqueue(act view.Enqueue) tea.Cmd {
	items := s.pickedItems()
	if len(items) == 0 {
		track, ok := s.list.Focused()
		if !ok {
			return nil
		}

		items = []queue.Item{queue.ItemOf(track)}
	}

	player := s.rt.Player

	return s.rt.Call(func(ctx context.Context) error { return act(ctx, player, items) })
}

// addAlbum appends the album of the track under the cursor to the queue, as A does on a track
// in the Artists view. The album loads from the listed source, and how that went sets the
// source's status.
//
// Returns:
//   - tea.Cmd: the command that loads and adds the album, or nil when the cursor is on no loaded
//     track. It is nil too when the track has no album or no source is active.
func (s *State) addAlbum() tea.Cmd {
	track, ok := s.list.Focused()
	src, active := s.rt.Lineup.Active()

	if !ok || track.AlbumRef == "" || !active {
		return nil
	}

	_, gen := s.rt.Lineup.Generation()
	browser, ref, player := src.Browser, track.AlbumRef, s.rt.Player

	return s.rt.Load(src.Key, gen, func(ctx context.Context) ([]queue.Item, error) {
		tracks, err := browser.AlbumTracks(ctx, ref)
		if err != nil {
			return nil, fmt.Errorf("load album: %w", err)
		}

		return queue.Of(tracks), nil
	}, func(ctx context.Context, items []queue.Item) error {
		return view.AddToQueue(ctx, player, items)
	})
}

// from returns the loaded tracks from a row on as queue items, up to the first row that is not
// loaded.
//
// Parameters:
//   - first: the first row.
//   - limit: the most items to return.
//
// Returns:
//   - []queue.Item: the items in listing order, or nil when the first row is not loaded.
func (s *State) from(first, limit int) []queue.Item {
	var items []queue.Item

	for i := first; i < first+limit; i++ {
		track, ok := s.list.Row(i)
		if !ok {
			break
		}

		items = append(items, queue.ItemOf(track))
	}

	return items
}

// toggleFavorites turns Favorites only on or off: the source's favorite tracks alone, in the
// order in use, or every track again, from the top.
//
// Returns:
//   - tea.Cmd: the commands for the first pages, or nil while gofi keeps no favorites.
func (s *State) toggleFavorites() tea.Cmd {
	if s.rt.Favorites == nil {
		return nil
	}

	s.favorites = !s.favorites

	return s.listAgain()
}

// listAgain lists the source again from the top, as a new source does.
//
// Returns:
//   - tea.Cmd: the commands for the first pages.
func (s *State) listAgain() tea.Cmd {
	// A listing of no generation is listed again at once, from the source's first track.
	s.list.Reset(s.list.Key(), 0, nil, catalog.Paging{Rows: 0, Local: false})

	return s.Open()
}

// sortText returns the sort picker's text: the order the view lists in.
//
// Returns:
//   - string: the text.
func (s *State) sortText() string {
	return caption.TrackSortName(s.order.InUse())
}

// sortBy chooses the order the tracks list in, every track or the favorites alone, which stays for
// the session. Choosing the order in use again runs it the other
// way, where the source lists it so, and another order runs its own way first. When the order or
// its direction changes, the source lists again from the top.
//
// Parameters:
//   - chosen: the chosen order.
//
// Returns:
//   - tea.Cmd: the commands for the first pages, or nil when the listing stays the same.
func (s *State) sortBy(chosen catalog.TrackSort) tea.Cmd {
	if !s.order.Choose(chosen) {
		return nil
	}

	return s.listAgain()
}

// play replaces the queue with the tracks the user picked and plays the first. With none picked,
// it queues the track under the cursor and the loaded tracks after it, as many as a page holds, up
// to the first track still loading.
//
// Returns:
//   - tea.Cmd: the play command, or nil when nothing is picked and the cursor is on no loaded
//     track.
func (s *State) play() tea.Cmd {
	items := s.pickedItems()
	if len(items) == 0 {
		items = s.from(s.list.Cursor(), playLimit)
	}

	if len(items) == 0 {
		return nil
	}

	player := s.rt.Player

	return s.rt.Call(func(ctx context.Context) error {
		err := player.Play(ctx, items, 0)
		if err != nil {
			return fmt.Errorf("play: %w", err)
		}

		return nil
	})
}

// binds reports whether the Tracks view acts on a key with its listing: enter, the add keys, the
// select keys, esc while the user picked tracks, and the list keys.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - bool: whether the key is one the listing takes.
func (s *State) binds(key string) bool {
	switch key {
	case keymap.Enter, keymap.Add, keymap.AddAlbum, keymap.AddAlbumShift, keymap.Select, keymap.SelectUp,
		keymap.SelectDown:
		return true
	case keymap.Esc:
		return s.list.Selection.Len() > 0
	default:
		return paging.Moves(key)
	}
}

// pickedItems returns the tracks the user picked as queue items, in listing order.
//
// Returns:
//   - []queue.Item: the items, or nil while none is picked.
func (s *State) pickedItems() []queue.Item {
	tracks := s.list.Picked()
	if len(tracks) == 0 {
		return nil
	}

	return queue.OfList(tracks, catalog.Origin{Source: "", Ref: ""})
}
