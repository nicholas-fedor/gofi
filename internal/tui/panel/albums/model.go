// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/components/grid"
	"github.com/nicholas-fedor/gofi/internal/tui/components/list"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/albums/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// listedArtist is the artist whose albums the Albums view lists, on the active source.
type listedArtist struct {
	// Ref is the artist's Ref on the active source, for [catalog.AlbumQuery], or "" while the view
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
	// detail is the album detail, which shows in place of the list while it is open.
	detail *detail.Detail
	// albums lists the albums of the active source in the order in use. Otherwise it lists the
	// favorite albums alone, or the albums of one artist while the filter is set. It follows the
	// current generation as it loads and keeps its rows until the view lists again.
	albums *list.List[catalog.Album]
	// artist is the artist whose albums the view lists, or the zero filter for every album.
	artist listedArtist
	// source is the display name of the listed source, such as "Local".
	source string
	// held is the Ref of the album the cursor goes back to once its row loads, after a scan listed
	// the local files again. It is "" when the cursor stays where it is.
	held string
	// pickers is the source and sort pickers in the panel's top border, with their menus.
	pickers menu.Pickers
	// shelf is the genre or decade the view lists, and what the sort menu lists.
	shelf shelf
	// order is the order of the listing and the orders the active source offers.
	order order
	// grid is the cover grid, which shows in place of the list while it is on.
	grid grid.State
}

// order is the order of the Albums view's listing, as its sort menu chooses it, and the orders the
// active source offers. The orders chosen stay for the session: one for every album of a source,
// and one for an artist's albums. Favorites only lists the source's favorite albums alone, while
// gofi keeps favorites.
type order struct {
	// offered are the orders the active source lists albums in, in menu order.
	offered []catalog.AlbumSort
	// reversible are the offered orders the active source also lists the other way.
	reversible []catalog.AlbumSort
	// all is the order chosen for every album of a source.
	all catalog.AlbumSort
	// artist is the order chosen for one artist's albums.
	artist catalog.AlbumSort
	// favorites reports whether Favorites only is chosen for every album of a source, rather than
	// every album in the order chosen.
	favorites bool
	// allReversed reports whether the order chosen for every album runs the other way.
	allReversed bool
	// artistReversed reports whether the order chosen for one artist's albums runs the other way.
	artistReversed bool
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
		detail:  detail.New(rt),
		albums:  list.New(func(page list.PageMsg[catalog.Album]) tea.Msg { return pageMsg{PageMsg: page} }),
		artist:  listedArtist{Ref: "", Name: ""},
		source:  "",
		held:    "",
		order:   newOrder(),
		grid:    grid.New(),
		pickers: menu.Pickers{},
		shelf:   shelf{genre: "", genres: nil, decades: nil, decade: 0, menu: menuOrders},
	}

	state.pickers = menu.NewPickers(view.ActiveSources{Lineup: rt.Lineup}, sorts{state: state})

	return state
}

// Tab returns the Albums tab, which finds albums and has the sidebar count each source's albums.
//
// Returns:
//   - view.Tab: the tab.
func Tab() view.Tab {
	return view.Tab{
		Title: title, Icon: style.IconAlbums, Find: catalog.KindAlbums, Count: sourcelist.CountAlbums,
		Number: view.TabAlbums, Finds: true, Browses: false,
	}
}

// Help returns a group with no entries, so the help overlay lists only the global groups over
// the view.
//
// Returns:
//   - keymap.Group: the empty group.
func (s *State) Help() keymap.Group {
	return keymap.Group{Title: "", Entries: nil}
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

	s.albums.Resize(max(area.Height-style.BorderCells-table.HeaderRows, 0))
	s.grid.Fit(area.Width, area.Height)

	s.detail.Resize(area.Height)

	return s.load()
}

// Show lists the active source from its first album. It names the source and offers its album
// orders in the sort menu. It empties the albums, the cursor and the scroll position. The caller
// loads.
func (s *State) Show() {
	src, _ := s.rt.Lineup.Active()

	s.source = src.Name
	s.order.offer(src.Sorts, src.Reversible)
	s.albums.Reset(src.Key, 0, nil)

	s.held = ""
}

// filter sets the artist whose albums the view lists, or the zero filter for every album, in
// place of a genre or a decade. The caller lists the source again with Show and load.
//
// Parameters:
//   - artist: the artist.
func (s *State) filter(artist listedArtist) {
	s.artist = artist
	s.shelf.genre, s.shelf.decade = "", 0
}

// keep moves the cursor back to the album it was on before the local files were listed again,
// once the album's row has loaded. Albums added or removed before it move it by a few rows, so it
// is looked for among the rows around the cursor.
func (s *State) keep() {
	if s.held == "" {
		return
	}

	index, ok := s.albums.Find(func(album *catalog.Album) bool { return album.Ref == s.held })
	if !ok {
		return
	}

	s.albums.Point(index)

	s.held = ""
}

// listsEvery reports whether the view lists every album of the active source, in an order that
// lists each once, so the listing's length counts the source's albums.
//
// Returns:
//   - bool: whether it does.
func (s *State) listsEvery() bool {
	return s.artist.Ref == "" && !s.shelf.filtered() && s.order.inUse(s.artist) != catalog.SortRandom &&
		!s.listsFavorites()
}

// listsFavorites reports whether the view lists the active source's favorite albums alone.
//
// Returns:
//   - bool: whether it does.
func (s *State) listsFavorites() bool {
	return s.order.favoritesOnly(s.artist, s.rt.Favorites != nil) && !s.shelf.filtered()
}

// rescan lists the active source again with the cursor and the scroll position kept, as after a
// scan listed the local files again. The cursor goes back to its album once the album's row
// loads. The caller loads in the new generation.
func (s *State) rescan() {
	held := ""
	if album, ok := s.albums.Focused(); ok {
		held = album.Ref
	}

	s.albums.Window.Reset()

	s.held = held
}

// chosen returns the order chosen for a listing, which stays for the session.
//
// Parameters:
//   - filter: the listing's artist filter. While it is set, the listing holds one artist's
//     albums, which have an order of their own.
//
// Returns:
//   - catalog.AlbumSort: the order.
func (o *order) chosen(filter listedArtist) catalog.AlbumSort {
	if filter.Ref != "" {
		return o.artist
	}

	return o.all
}

// favoritesOnly reports whether a listing holds the active source's favorite albums alone, as
// Favorites only lists every album of a source.
//
// Parameters:
//   - filter: the listing's artist filter. One artist's albums list in an order alone.
//   - liked: whether gofi keeps favorites, so Favorites only is offered.
//
// Returns:
//   - bool: whether the listing holds the favorites alone.
func (o *order) favoritesOnly(filter listedArtist, liked bool) bool {
	return o.favorites && liked && filter.Ref == ""
}

// inUse returns the order a listing uses: the order chosen for it when the active source offers
// that order, and recently added otherwise. The choice is kept, so it comes back once a source
// that offers it is active.
//
// Parameters:
//   - filter: the listing's artist filter, which picks the order chosen for one artist's albums
//     while it is set.
//
// Returns:
//   - catalog.AlbumSort: the order.
func (o *order) inUse(filter listedArtist) catalog.AlbumSort {
	return catalog.SupportedSort(o.offered, o.chosen(filter))
}

// offer takes the orders the active source lists albums in, and those it also lists the other
// way. A source that names none offers recently added alone, which every source supports.
//
// Parameters:
//   - orders: the source's orders, in menu order, which offer copies.
//   - reversible: the orders the source also lists the other way, which offer copies.
func (o *order) offer(orders, reversible []catalog.AlbumSort) {
	o.offered = slices.Clone(orders)
	if len(o.offered) == 0 {
		o.offered = []catalog.AlbumSort{catalog.SortAdded}
	}

	o.reversible = slices.Clone(reversible)
}

// reversed reports whether a listing runs its order the other way: the order chosen for it was
// flipped, and the active source lists the order in use the other way.
//
// Parameters:
//   - filter: the listing's artist filter, which picks the order chosen for one artist's albums
//     while it is set.
//
// Returns:
//   - bool: whether the listing runs the other way.
func (o *order) reversed(filter listedArtist) bool {
	flipped := o.allReversed
	if filter.Ref != "" {
		flipped = o.artistReversed
	}

	return flipped && slices.Contains(o.reversible, o.inUse(filter))
}

// newOrder returns the session's orders at their defaults, with no orders offered yet. The
// defaults are recently added for every album and year for an artist's albums.
//
// Returns:
//   - order: the orders.
func newOrder() order {
	return order{
		offered: nil, reversible: nil, all: catalog.SortAdded, artist: catalog.SortYear, favorites: false,
		allReversed: false, artistReversed: false,
	}
}
