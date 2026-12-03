// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"context"
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// sorts is the sort side of the Albums view's pickers. Its menu offers the orders the active
// source offers and, below a rule, Favorites only, while the view offers it. It offers nothing
// while the album detail shows.
type sorts struct {
	// state is the view.
	state *State
}

// The Albums view's orders serve its pickers.
var _ menu.Sorts = sorts{state: nil}

// Key acts on a key press. While a menu of the panel's pickers shows, the menu takes every key
// but the quit keys. While the album detail shows, it takes its keys. Otherwise:
//   - [ and ] ask the TUI to make the source before or after the active one active.
//   - ctrl+s opens the source menu, and ctrl+o the sort menu.
//   - the grid's keys move between its cards and v shows the list or the grid.
//   - enter opens the album under the cursor in the album detail.
//   - a and A add the album under the cursor to the queue.
//   - esc leaves a genre's or a decade's albums, and an artist's albums, which the TUI handles.
//   - the list keys move the cursor.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the view took the key. The view leaves the keys it binds none of to the TUI.
func (s *State) Key(key, _ string) (tea.Cmd, bool) {
	switch {
	case s.pickers.Menu():
		cmd, ok := s.pickers.Key(key)
		s.settleShelf()

		return cmd, ok
	case s.detail.Showing():
		if key == keymap.PrevSource || key == keymap.NextSource {
			return s.pickers.Key(key)
		}

		return s.detail.Key(key)
	default:
		// The pickers, the grid and the list act on the key below.
	}

	if cmd, ok := s.pickers.Key(key); ok {
		return cmd, true
	}

	if s.grid.Key(key, s.albums) {
		return s.load(), true
	}

	return s.listKey(key)
}

// listFavorites lists the active source's favorite albums alone, from the top in a new
// generation, as a new order does.
//
// Returns:
//   - tea.Cmd: the commands for the first pages, or nil when the view lists them already.
func (s *State) listFavorites() tea.Cmd {
	if s.listsFavorites() {
		return nil
	}

	s.order.favorites = true
	s.shelf.genre, s.shelf.decade = "", 0

	return s.listAgain()
}

// sortBy chooses the order of the listing the view shows: every album of the active source, or
// the artist's albums while the artist filter is set. The choice stays for the session, and every
// album of the source lists again in place of its favorites alone. When the order in use changes,
// the active source is listed again from the top in a new generation, as a source switch does.
// The new generation cancels the requests made in the order before it. The artist filter stays.
//
// Parameters:
//   - chosen: the chosen order.
//
// Returns:
//   - tea.Cmd: the commands for the first pages in the new order, or nil when the order in use
//     stays the same.
func (s *State) sortBy(chosen catalog.AlbumSort) tea.Cmd {
	before, favored := s.order.inUse(s.artist), s.listsFavorites()

	if s.artist.Ref != "" {
		s.order.artist = chosen
	} else {
		s.order.all, s.order.favorites = chosen, false
	}

	if s.order.inUse(s.artist) == before && !favored {
		return nil
	}

	return s.listAgain()
}

// InUse returns the entry the view lists in: the genre or the decade in its menu, Favorites only,
// or the order in use.
//
// Returns:
//   - int: the entry.
func (o sorts) InUse() int {
	state := o.state

	switch {
	case state.shelf.menu != menuOrders:
		return state.shelf.inUse()
	case state.listsFavorites():
		return len(state.order.offered)
	default:
		return max(slices.Index(state.order.offered, state.order.inUse(state.artist)), 0)
	}
}

// Names returns the sort menu's entries: each order the active source offers, then Favorites only,
// Genre… and Decade… where the view offers them. While a menu of genres or decades shows in its
// place, its entries are Any and each genre or decade.
//
// Returns:
//   - []string: the entries, or nil while the album detail shows.
func (o sorts) Names() []string {
	state := o.state
	if state.detail.Showing() {
		return nil
	}

	if state.shelf.menu != menuOrders {
		return state.shelf.names()
	}

	extras := state.extras()

	names := make([]string, 0, len(state.order.offered)+len(extras))
	for _, order := range state.order.offered {
		names = append(names, caption.SortName(order))
	}

	for _, entry := range extras {
		switch entry {
		case extraFavorites:
			names = append(names, caption.FavoritesOnly)
		case extraGenres:
			names = append(names, caption.GenreMenuLabel)
		default:
			names = append(names, caption.DecadeMenuLabel)
		}
	}

	return names
}

// Rule returns the entry a rule shows above: the first entry below the orders, or the first genre
// or decade below Any.
//
// Returns:
//   - int: the entry, or 0 for no rule.
func (o sorts) Rule() int {
	switch {
	case o.state.shelf.menu != menuOrders:
		return 1
	case len(o.state.extras()) == 0:
		return 0
	default:
		return len(o.state.order.offered)
	}
}

// Sort acts on the entry chosen: an order lists the albums in it, Favorites only the favorite
// albums alone, and Genre… or Decade… asks the source for the menu that shows in the sort menu's
// place. In that menu, a genre or a decade lists its albums, and Any lists every album.
//
// Parameters:
//   - at: the entry chosen.
//
// Returns:
//   - tea.Cmd: the commands for the first pages or for the menu, or nil when the view lists in the
//     entry already.
func (o sorts) Sort(at int) tea.Cmd {
	state := o.state

	if state.shelf.menu != menuOrders {
		return state.chooseShelf(at)
	}

	if at < len(state.order.offered) {
		return state.sortBy(state.order.offered[at])
	}

	extras := state.extras()
	if at-len(state.order.offered) >= len(extras) {
		return nil
	}

	switch extras[at-len(state.order.offered)] {
	case extraFavorites:
		return state.listFavorites()
	case extraGenres:
		return state.askShelves(menuGenres)
	default:
		return state.askShelves(menuDecades)
	}
}

// add loads the tracks of the album under the cursor and appends them to the queue, outside the
// update loop.
//
// Returns:
//   - tea.Cmd: the command, or nil when there is no source or the cursor is on no loaded album.
func (s *State) add() tea.Cmd {
	ctrl := s.rt.Player

	return s.withFocused(func(ctx context.Context, items []queue.Item) error {
		err := ctrl.Add(ctx, items)
		if err != nil {
			return fmt.Errorf("add: %w", err)
		}

		return nil
	})
}

// play loads the tracks of the album under the cursor and plays them from the first, in place of
// the queue, outside the update loop, as the album detail's Play and Shuffle buttons do.
//
// Parameters:
//   - msg: the ask, which says whether shuffle turns on first.
//
// Returns:
//   - tea.Cmd: the command, or nil when there is no source or the cursor is on no loaded album.
func (s *State) play(msg *playMsg) tea.Cmd {
	ctrl, button := s.rt.Player, detail.PlayZone{Shuffle: msg.shuffle}

	return s.withFocused(func(ctx context.Context, items []queue.Item) error {
		return detail.Start(ctx, button, ctrl, items)
	})
}

// withFocused loads the tracks of the album under the cursor outside the update loop and hands
// them to start. The load reports how it went for the active source in the current generation.
//
// Parameters:
//   - start: what to do with the tracks, such as adding them to the queue.
//
// Returns:
//   - tea.Cmd: the command, or nil when there is no source or the cursor is on no loaded album.
func (s *State) withFocused(start func(ctx context.Context, items []queue.Item) error) tea.Cmd {
	src, ok := s.rt.Lineup.Active()
	if !ok {
		return nil
	}

	album, ok := s.albums.Focused()
	if !ok {
		return nil
	}

	_, gen := s.rt.Lineup.Generation()
	browser, ref := src.Browser, album.Ref

	return s.rt.Load(src.Key, gen, func(ctx context.Context) ([]queue.Item, error) {
		return source.AlbumItems(ctx, browser, ref)
	}, start)
}

// listAgain lists the active source again from the top in a new generation.
//
// Returns:
//   - tea.Cmd: the commands for the first pages.
func (s *State) listAgain() tea.Cmd {
	s.rt.Lineup.Bump()
	s.Show()

	return s.load()
}

// listKey acts on the list's keys: enter opens the album under the cursor, a and A add it, esc
// asks the TUI to leave the artist whose albums the view lists, and the list keys move the cursor.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the key is one the list takes.
func (s *State) listKey(key string) (tea.Cmd, bool) {
	switch key {
	case keymap.Enter:
		return s.openFocused(), true
	case keymap.Add, keymap.AddAlbum, keymap.AddAlbumShift:
		return s.add(), true
	case keymap.Esc:
		if s.shelf.filtered() {
			s.shelf.genre, s.shelf.decade = "", 0

			return s.listAgain(), true
		}

		if s.artist.Ref == "" {
			return nil, false
		}

		return func() tea.Msg { return view.CloseArtistMsg{} }, true
	default:
		if !paging.Moves(key) {
			return nil, false
		}

		s.held = ""
		s.albums.Move(key)

		return s.load(), true
	}
}

// openFocused opens the album under the cursor in the album detail.
//
// Returns:
//   - tea.Cmd: the command that loads the album's tracks, or nil when there is no source or the
//     cursor is on no loaded album.
func (s *State) openFocused() tea.Cmd {
	album, ok := s.albums.Focused()
	if _, active := s.rt.Lineup.Active(); !active || !ok {
		return nil
	}

	return s.detail.Open(&album, "")
}
