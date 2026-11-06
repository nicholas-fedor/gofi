// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/grid"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/list"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// Artist is the artist whose albums the Albums view lists, on the active source.
type Artist struct {
	// Ref is the artist's Ref on the active source, for [media.AlbumQuery], or "" while the view
	// lists every album.
	Ref string
	// Name is the artist's display name, which the breadcrumb ends with.
	Name string
}

// State is the state of the Albums view: the albums of the active source that have loaded, the
// cursor and the scroll position, the cover grid, the order of the listing and the artist filter.
// The pages load under the lineup's generation, so a source switch, a refresh or a new order
// cancels the requests made before it.
//
// It holds no lock, so only the update loop may use it.
type State struct {
	// rt is how the view reaches the sources, the player and the TUI.
	rt *view.Runtime
	// detail is the album detail that shows in place of the list, or nil.
	detail *albumDetail
	// albums lists the albums of the active source in the order in use. Otherwise it lists the
	// favorite albums alone, or the albums of one artist while the filter is set. It follows the
	// current generation as it loads and keeps its rows until the view lists again.
	albums *list.List[media.Album]
	// artist is the artist whose albums the view lists, or the zero filter for every album.
	artist Artist
	// source is the display name of the listed source, such as "Local".
	source string
	// held is the Ref of the album the cursor goes back to once its row loads, after a scan listed
	// the local files again. It is "" when the cursor stays where it is.
	held string
	// pickers is the source and sort pickers in the panel's top border, with their menus.
	pickers view.Pickers
	// order is the order of the listing and the orders the active source offers.
	order order
	// grid is the cover grid, which shows in place of the list while it is on.
	grid grid.State
	// height is the height of the panel, border included, which the album detail fits.
	height int
}

// The Albums view is a tab's view.
var _ view.View = (*State)(nil)

// New returns the Albums view with nothing listed, in the session's default orders: recently
// added for every album, and year for an artist's albums, as the Albums boards show them.
//
// Parameters:
//   - rt: the lineup, whose active source the view lists, the player a, A and the detail drive,
//     the favorites Favorites only lists, the clock, and how the view's loads run.
//
// Returns:
//   - *State: the view.
func New(rt *view.Runtime) *State {
	state := &State{
		rt:      rt,
		detail:  nil,
		albums:  list.New(func(page list.PageMsg[media.Album]) tea.Msg { return pageMsg{PageMsg: page} }),
		artist:  Artist{Ref: "", Name: ""},
		source:  "",
		held:    "",
		order:   newOrder(),
		grid:    grid.New(),
		pickers: view.Pickers{},
		height:  0,
	}

	state.pickers = view.NewPickers(view.ActiveSources{Lineup: rt.Lineup}, sorts{state: state})

	return state
}

// Filter sets the artist whose albums the view lists, or the zero filter for every album. The
// caller lists the source again with Show and Load.
//
// Parameters:
//   - artist: the artist.
func (s *State) Filter(artist Artist) {
	s.artist = artist
}

// Relist lists the active source again with the cursor and the scroll position kept, as after a
// scan listed the local files again. The cursor goes back to its album once the album's row
// loads. The caller starts a new generation and loads.
func (s *State) Relist() {
	held := ""
	if album, ok := s.albums.Focused(); ok {
		held = album.Ref
	}

	s.albums.Clear()

	s.held = held
}

// Resize takes the panel the view draws in: the list's rows, the grid's size and the album
// detail's height. It keeps the cursor in view and asks for the albums the larger list may now
// show. An empty panel closes the menus.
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

	s.height = area.Height
	s.albums.Resize(max(area.Height-style.BorderCells-table.HeaderRows, 0))
	s.grid.Fit(area.Width, area.Height)

	if s.detail != nil {
		s.detail.list.Resize(area.Height)
	}

	return s.Load()
}

// Show lists the active source from its first album. It names the source and offers its album
// orders in the sort menu. It empties the albums, the cursor and the scroll position. The caller
// loads.
func (s *State) Show() {
	src, _ := s.rt.Lineup.Active()

	s.source = src.Name
	s.order.offer(src.Sorts)
	s.albums.Reset(src.Key, 0, nil)

	s.held = ""
}

// keep moves the cursor back to the album it was on before the local files were listed again,
// once the album's row has loaded. Albums added or removed before it move it by a few rows, so it
// is looked for among the rows around the cursor.
func (s *State) keep() {
	if s.held == "" {
		return
	}

	index, ok := s.albums.Find(func(album *media.Album) bool { return album.Ref == s.held })
	if !ok {
		return
	}

	s.albums.Point(index)

	s.held = ""
}

// listsFavorites reports whether the view lists the active source's favorite albums alone.
//
// Returns:
//   - bool: whether it does.
func (s *State) listsFavorites() bool {
	return s.order.favoritesOnly(s.artist, s.rt.Favorites != nil)
}
