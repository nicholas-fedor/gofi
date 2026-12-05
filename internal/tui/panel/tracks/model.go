// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tracks

import (
	"context"
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/list"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// State is the state of the Tracks view: the listing of the active source's tracks, with its
// cursor and scroll position. It lists one source under one generation of the lineup.
// Opening the view, or a key press in it, follows a new active source or generation by starting
// a new listing. So the pages of an old listing never land in it.
//
// It holds no lock, so only the update loop may use it. The pages load outside the loop under
// the generation's context and come back as pageMsg.
type State struct {
	// down is why the source could not be connected, or nil.
	down error
	// rt is how the view reaches the sources, the player and the TUI.
	rt *view.Runtime
	// list is the listing of the source's tracks.
	list *list.List[catalog.Track]
	// source is the display name of the source the view lists, such as "Local".
	source string
	// pickers is the source and sort pickers in the panel's top border, with the menu one of
	// them shows.
	pickers menu.Pickers
	// order is the order the view lists every track in, and the orders the source offers.
	order order
	// favorites reports whether the view lists the source's favorite tracks alone.
	favorites bool
}

// order is the order of the Tracks view's listing, as its sort menu chooses it, and the orders the
// active source offers. The order chosen stays for the session.
type order struct {
	// offered are the orders the active source lists its tracks in, either way, in menu order. A
	// source that names none lists by artist alone, and only its own way.
	offered []catalog.TrackSort
	// chosen is the order chosen.
	chosen catalog.TrackSort
	// reversed reports whether the order chosen runs the other way.
	reversed bool
}

// The Tracks view is a tab's view.
var _ view.View = (*State)(nil)

// New returns a Tracks view that lists no source until it is opened.
//
// Parameters:
//   - rt: the lineup, whose active source the view lists, the player enter and a drive, the
//     favorites Favorites only lists, and how the view's calls and loads run.
//
// Returns:
//   - *State: the view.
func New(rt *view.Runtime) *State {
	state := &State{
		rt:        rt,
		down:      nil,
		list:      list.New(func(page list.PageMsg[catalog.Track]) tea.Msg { return pageMsg{PageMsg: page} }),
		pickers:   menu.Pickers{},
		order:     order{offered: nil, chosen: catalog.TrackArtist, reversed: false},
		source:    "",
		favorites: false,
	}

	state.pickers = menu.NewPickers(view.ActiveSources{Lineup: rt.Lineup}, sorts{state: state})

	return state
}

// Tab returns the Tracks tab, which finds tracks and browses the active source.
//
// The sidebar counts each source's tracks while the tab shows.
//
// Returns:
//   - view.Tab: the tab.
func Tab() view.Tab {
	return view.Tab{
		Title: title, Icon: style.IconTracks, Find: catalog.KindTracks, Count: sourcelist.CountTracks,
		Number: view.TabTracks, Finds: true, Browses: true,
	}
}

// Art returns no art tiles, since the Tracks view shows no cover.
//
// Parameters:
//   - _: unused.
//
// Returns:
//   - []artwork.Want: always nil.
func (s *State) Art(layout.Rect) []artwork.Want {
	return nil
}

// Crumbs returns the view's title, its place in the breadcrumb.
//
// Returns:
//   - []string: the title.
func (s *State) Crumbs() []string {
	return []string{title}
}

// Focused returns the track under the cursor as the row the shared keys act on.
//
// Returns:
//   - view.Row: the row of the track.
//   - bool: whether the cursor is on a loaded track.
func (s *State) Focused() (view.Row, bool) {
	row := view.RowOf(favorites.KindTrack)
	track, ok := s.list.Focused()

	row.Track = track

	return row, ok
}

// Help returns a group with no entries, so the help overlay lists only the global groups over
// the view.
//
// Returns:
//   - keymap.Group: the empty group.
func (s *State) Help() keymap.Group {
	return keymap.Group{Title: "", Entries: nil}
}

// Marked appends the keys of the tracks that have loaded.
//
// Parameters:
//   - keys: the keys so far.
//
// Returns:
//   - []favorites.Key: keys with the view's.
func (s *State) Marked(keys []favorites.Key) []favorites.Key {
	return view.TrackKeys(keys, s.list.All())
}

// Menu reports whether a menu of the panel's pickers shows.
//
// Returns:
//   - bool: whether the source or the sort menu shows.
func (s *State) Menu() bool {
	return s.pickers.Menu()
}

// Open lists the active source when the Tracks view opens, or after the source changes or is
// refreshed while it shows, with the panel's menus closed. It asks for the pages the list shows.
// The source and generation the view lists already keep what has loaded and where the cursor is.
//
// Returns:
//   - tea.Cmd: the commands for the missing pages, or nil.
func (s *State) Open() tea.Cmd {
	s.pickers.Close()
	s.sync()

	return s.load()
}

// Picked returns the loaded tracks the user picked, in listing order.
//
// Returns:
//   - []view.Row: the rows of the tracks, or nil while none is picked.
func (s *State) Picked() []view.Row {
	return view.TrackRows(s.list.Picked())
}

// Resize takes the panel the view draws in and keeps the cursor in view. It asks for the tracks
// the larger list may now show. It never starts a listing. Before the view opens, it asks for
// nothing. After the source changes, it asks for nothing until the view opens again. An empty
// panel closes the menus.
//
// Parameters:
//   - area: the panel, border included.
//
// Returns:
//   - tea.Cmd: the commands for the missing pages, or nil.
func (s *State) Resize(area layout.Rect) tea.Cmd {
	if area.Height == 0 {
		s.pickers.Close()
	}

	s.list.Resize(max(area.Height-style.BorderCells-table.HeaderRows, 0))

	return s.load()
}

// Typing reports whether a field of the view has the focus, which the Tracks view never has, since
// it shows no field.
//
// Returns:
//   - bool: always false.
func (s *State) Typing() bool {
	return false
}

// load asks the source for the pages missing around the cursor, under the current generation.
//
// Returns:
//   - tea.Cmd: one command per missing page, or nil when none is missing or the source lists no
//     tracks. It is nil too when the listing belongs to an older generation, which the next open
//     or key press replaces.
func (s *State) load() tea.Cmd {
	ctx, gen := s.rt.Lineup.Generation()

	return s.list.Load(ctx, gen)
}

// sync makes the view list the active source under the current generation. A new source or
// generation empties the list and starts it from the first track. A source that could not be
// connected shows the failure, and one that lists no tracks shows the
// note that it lists no tracks. While Favorites only lists them, the favorites list the source's
// favorite tracks in its place.
//
// Returns:
//   - bool: whether the view lists a new source or generation. The one it lists already, and no
//     source, change nothing.
func (s *State) sync() bool {
	_, gen := s.rt.Lineup.Generation()
	src, ok := s.rt.Lineup.Active()

	if !ok || (gen == s.list.Gen() && src.Key == s.list.Key()) {
		return false
	}

	lister, lists := src.Tracks, src.Tracks != nil
	if s.favorites && s.rt.Favorites != nil {
		lister, lists = favoriteTracks{lister: s.rt.Favorites, key: src.Key}, true
	}

	s.source, s.down = src.Name, src.Err
	s.order.offered = slices.Clone(src.TrackSorts)

	var pager list.Pager[catalog.Track]

	if lists && src.Err == nil {
		pager = pagerOf(lister, s.order.inUse(), s.order.flipped())
	}

	s.list.Reset(src.Key, gen, pager)

	return true
}

// pagerOf returns what asks a source for a page of its tracks in an order.
//
// Parameters:
//   - lister: lists the source's tracks, or its favorite tracks.
//   - sort: the order.
//   - reversed: whether the order runs the other way.
//
// Returns:
//   - list.Pager[catalog.Track]: the pager.
func pagerOf(lister source.TrackBrowser, sort catalog.TrackSort, reversed bool) list.Pager[catalog.Track] {
	return func(ctx context.Context, offset, limit int) (catalog.Page[catalog.Track], error) {
		page, err := lister.Tracks(ctx, catalog.TrackQuery{
			Offset: offset, Limit: limit, Sort: sort, Reversed: reversed,
		})
		if err != nil {
			return catalog.Page[catalog.Track]{}, fmt.Errorf("load tracks: %w", err)
		}

		return page, nil
	}
}

// flipped reports whether the listing runs its order the other way: the order chosen was flipped,
// and the active source lists the order in use either way.
//
// Returns:
//   - bool: whether the listing runs the other way.
func (o *order) flipped() bool {
	return o.reversed && slices.Contains(o.offered, o.inUse())
}

// inUse returns the order the listing runs in: the order chosen, where the active source offers
// it, or by artist.
//
// Returns:
//   - catalog.TrackSort: the order.
func (o *order) inUse() catalog.TrackSort {
	return catalog.SupportedSort(o.offered, o.chosen)
}

// menu returns the orders the sort menu offers: those the active source offers, or by artist
// alone.
//
// Returns:
//   - []catalog.TrackSort: the orders, in menu order.
func (o *order) menu() []catalog.TrackSort {
	if len(o.offered) == 0 {
		return []catalog.TrackSort{catalog.TrackArtist}
	}

	return o.offered
}
