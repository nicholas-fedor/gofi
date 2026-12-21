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
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// sorts is the sort side of the Albums view's pickers. Its menu offers the orders the active source
// offers and, below a rule, Genre… and Decade… where the source lists its albums that way. It
// offers nothing while the album detail shows.
type sorts struct {
	// state is the view.
	state *State
}

// favoritesToggle is the Favorites only filter of the Albums view's top border.
type favoritesToggle struct {
	// state is the view.
	state *State
}

// The Albums view's orders serve its pickers.
var _ menu.Sorts = sorts{state: nil}

// The Albums view's Favorites only serves its pickers.
var _ menu.Favorites = favoritesToggle{state: nil}

// Key acts on a key press. A menu of the panel's pickers takes every key but the quit keys while it
// shows, and the album detail its own keys. Otherwise:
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
		// The pickers, the grid, and the list act on the key below.
	}

	if cmd, ok := s.pickers.Key(key); ok {
		return cmd, true
	}

	if s.grid.Key(key, s.albums) {
		return s.load(), true
	}

	return s.listKey(key)
}

// toggleFavorites turns Favorites only on or off. On, the view lists the active source's favorite
// albums alone, in the order in use. Off, it lists every album again. Either way the view lists
// from the top in a new generation, and a genre's or a decade's listing ends.
//
// Returns:
//   - tea.Cmd: the commands for the first pages.
func (s *State) toggleFavorites() tea.Cmd {
	s.order.favorites = !s.listsFavorites()
	s.shelf.genre, s.shelf.decade = "", 0

	return s.listAgain()
}

// sortBy chooses the order of the listing the view shows. That is every album of the active source,
// its favorite albums while the favorites toggle is on, or the artist's albums while the artist
// filter is set.
//
// The choice stays for the session. Choosing the order in use again runs it the other way, where
// the source lists it so, and another order runs its own way first.
//
// When the order in use or its direction changes, the active source is listed again from the top.
// That ends the requests made in the order before it.
//
// The artist filter stays, and so do the other views' listings.
//
// Parameters:
//   - chosen: the chosen order.
//
// Returns:
//   - tea.Cmd: the commands for the first pages in the new order, or nil when the order in use
//     stays the same.
func (s *State) sortBy(chosen catalog.AlbumSort) tea.Cmd {
	if !s.order.of(s.artist).Choose(chosen) {
		return nil
	}

	return s.listAgain()
}

// InUse returns the entry the view lists in, which is the genre or the decade in its menu, or the
// order in use.
//
// Returns:
//   - int: the entry.
func (o sorts) InUse() int {
	state := o.state

	switch {
	case state.shelf.menu != menuOrders:
		return state.shelf.inUse()
	default:
		return max(slices.Index(state.order.all.Menu(), state.order.inUse(state.artist)), 0)
	}
}

// Names returns the sort menu's entries, which are each order the active source offers and then
// Genre… and Decade… where the source offers them. While a menu of genres or decades shows in its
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

	names := make([]string, 0, len(state.order.all.Menu())+len(extras))
	for _, order := range state.order.all.Menu() {
		names = append(names, caption.SortName(order))
	}

	for _, entry := range extras {
		switch entry {
		case extraGenres:
			names = append(names, caption.GenreMenuLabel)
		default:
			names = append(names, caption.DecadeMenuLabel)
		}
	}

	return names
}

// Rule returns the entry a rule shows above, which is the first entry below the orders, or the
// first genre or decade below Any.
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
		return len(o.state.order.all.Menu())
	}
}

// Sort acts on the entry chosen.
//
// An order lists the albums in it, and Genre… or Decade… asks the source for the menu that shows in
// the sort menu's place. In that menu, a genre or a decade lists its albums, and Any lists every
// album.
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

	if at < len(state.order.all.Menu()) {
		return state.sortBy(state.order.all.Menu()[at])
	}

	extras := state.extras()
	if at-len(state.order.all.Menu()) >= len(extras) {
		return nil
	}

	switch extras[at-len(state.order.all.Menu())] {
	case extraGenres:
		return state.askShelves(menuGenres)
	default:
		return state.askShelves(menuDecades)
	}
}

// Offered reports whether the view offers Favorites only.
//
// Returns:
//   - bool: whether it does.
func (f favoritesToggle) Offered() bool {
	return f.state.favoritesOffered() && !f.state.detail.Showing()
}

// On reports whether the view lists the active source's favorite albums alone.
//
// Returns:
//   - bool: whether it does.
func (f favoritesToggle) On() bool {
	return f.state.listsFavorites()
}

// Toggle turns Favorites only on or off.
//
// Returns:
//   - tea.Cmd: the commands for the first pages.
func (f favoritesToggle) Toggle() tea.Cmd {
	return f.state.toggleFavorites()
}

// add loads the tracks of the album under the cursor and appends them to the queue, outside the
// update loop.
//
// Returns:
//   - tea.Cmd: the command, or nil when there is no source or the cursor is on no loaded album.
func (s *State) add() tea.Cmd {
	ctrl := s.rt.Player

	return s.withFocused(func(ctx context.Context, items []queue.Item) error {
		return view.AddToQueue(ctx, ctrl, items)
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
		tracks, err := browser.AlbumTracks(ctx, ref)
		if err != nil {
			return nil, fmt.Errorf("load album: %w", err)
		}

		return queue.Of(tracks), nil
	}, start)
}

// listAgain lists the active source again from the top, as in another order. The pages asked for
// before it are dropped as they land.
//
// Returns:
//   - tea.Cmd: the commands for the first pages.
func (s *State) listAgain() tea.Cmd {
	s.Show()

	return s.load()
}

// listKey acts on the list's keys. enter opens the album under the cursor, and the add keys add it.
// esc asks the TUI to leave the artist whose albums the view lists. The list keys move the cursor.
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
