// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tracks

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// sorts is the sort side of the Tracks view's pickers. Its menu offers the one order the view
// lists in and, below a rule, Favorites only, while gofi keeps favorites.
type sorts struct {
	// state is the view.
	state *State
}

// playLimit is the most tracks enter queues: the track under the cursor and the loaded tracks
// after it, as many as a page holds.
const playLimit = catalog.DefaultPageSize

// sortLabel names the order of the Tracks view's listing. The local files list by each track's
// artist, then album and track number, and the servers list their tracks the way they keep them.
const sortLabel = "Artist"

// The Tracks view's orders serve its pickers.
var _ menu.Sorts = sorts{state: nil}

// Key acts on a key press. While a menu of the panel's pickers shows, the menu takes every key
// but the quit keys. Otherwise:
//   - [ and ] ask the TUI to make the source before or after the active one active.
//   - ctrl+s opens the source menu, and ctrl+o opens the sort menu while gofi keeps favorites.
//   - enter plays the tracks from the cursor on, up to a page of them.
//   - a adds the track under the cursor to the queue, and A adds its album.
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

	if !binds(key) {
		return nil, false
	}

	if s.sync() {
		return s.load(), true
	}

	switch key {
	case keymap.Enter:
		return s.play(), true
	case keymap.Add:
		return s.add(), true
	case keymap.AddAlbum, keymap.AddAlbumShift:
		return s.addAlbum(), true
	default:
		s.list.Move(key)

		return s.load(), true
	}
}

// InUse returns the entry the view lists in: Favorites only, or the one order.
//
// Returns:
//   - int: 1 while Favorites only lists, or 0.
func (o sorts) InUse() int {
	if o.state.favorites {
		return 1
	}

	return 0
}

// Names returns the sort menu's entries: the one order and Favorites only.
//
// Returns:
//   - []string: the entries, or nil while gofi keeps no favorites, which leaves the menu nothing
//     to offer.
func (o sorts) Names() []string {
	if o.state.rt.Favorites == nil {
		return nil
	}

	return []string{sortLabel, caption.FavoritesOnly}
}

// Rule returns the entry a rule shows above: Favorites only.
//
// Returns:
//   - int: 1.
func (sorts) Rule() int {
	return 1
}

// Sort lists every track, or the favorite tracks alone after the first entry.
//
// Parameters:
//   - at: the entry chosen.
//
// Returns:
//   - tea.Cmd: the commands for the first pages, or nil when the view lists them already.
func (o sorts) Sort(at int) tea.Cmd {
	if at > 0 {
		return o.state.listFavorites()
	}

	return o.state.listEvery()
}

// add appends the track under the cursor to the queue.
//
// Returns:
//   - tea.Cmd: the add command, or nil when the cursor is on no loaded track.
func (s *State) add() tea.Cmd {
	track, ok := s.list.Focused()
	if !ok {
		return nil
	}

	player, items := s.rt.Player, []queue.Item{queue.ItemOf(track)}

	return s.rt.Call(func(ctx context.Context) error { return addAll(ctx, player, items) })
}

// addAlbum appends the album of the track under the cursor to the queue, as A does on a track
// in the Artists view. The album loads from the listed source, and how that went sets the
// source's status.
//
// Returns:
//   - tea.Cmd: the command that loads and adds the album, or nil when the cursor is on no loaded
//     track. It is nil too when the track names no album or no source is active.
func (s *State) addAlbum() tea.Cmd {
	track, ok := s.list.Focused()
	src, active := s.rt.Lineup.Active()

	if !ok || track.AlbumRef == "" || !active {
		return nil
	}

	_, gen := s.rt.Lineup.Generation()
	browser, ref, player := src.Browser, track.AlbumRef, s.rt.Player

	return s.rt.Load(src.Key, gen, func(ctx context.Context) ([]queue.Item, error) {
		return source.AlbumItems(ctx, browser, ref)
	}, func(ctx context.Context, items []queue.Item) error {
		return addAll(ctx, player, items)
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

// listEvery lists every track of the source again, from the top, in place of its favorites.
//
// Returns:
//   - tea.Cmd: the commands for the first pages, or nil when the view lists every track already.
func (s *State) listEvery() tea.Cmd {
	if !s.favorites {
		return nil
	}

	// A listing of no generation is listed again at once, from the source's first track.
	s.favorites = false
	s.list.Reset(s.list.Key(), 0, nil)

	return s.Open()
}

// listFavorites lists the source's favorite tracks alone, from the top.
//
// Returns:
//   - tea.Cmd: the commands for the first pages, or nil when the view lists them already or gofi
//     keeps no favorites.
func (s *State) listFavorites() tea.Cmd {
	if s.favorites || s.rt.Favorites == nil {
		return nil
	}

	s.favorites = true
	s.list.Reset(s.list.Key(), 0, nil)

	return s.Open()
}

// order returns the sort picker's text: the order the view lists in, or Favorites only.
//
// Returns:
//   - string: the text.
func (s *State) order() string {
	if s.favorites {
		return caption.FavoritesOnly
	}

	return sortLabel
}

// play replaces the queue with the track under the cursor and the loaded tracks after it, and
// plays the first. It queues as many as a page holds, up to the first track still loading.
//
// Returns:
//   - tea.Cmd: the play command, or nil when the cursor is on no loaded track.
func (s *State) play() tea.Cmd {
	items := s.from(s.list.Cursor(), playLimit)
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

// addAll appends items to the queue.
//
// Parameters:
//   - ctx: bounds the player's call.
//   - player: the player.
//   - items: the items to add.
//
// Returns:
//   - error: the player's refusal.
func addAll(ctx context.Context, player view.Player, items []queue.Item) error {
	err := player.Add(ctx, items)
	if err != nil {
		return fmt.Errorf("add: %w", err)
	}

	return nil
}

// binds reports whether the Tracks view acts on a key with its listing: enter, the add keys and
// the list keys.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - bool: whether the key is one the listing takes.
func binds(key string) bool {
	switch key {
	case keymap.Enter, keymap.Add, keymap.AddAlbum, keymap.AddAlbumShift:
		return true
	default:
		return paging.Moves(key)
	}
}
