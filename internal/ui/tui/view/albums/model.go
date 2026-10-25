// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// Source is a source the Albums view lists: its key, its display name, its browser and the orders
// it lists albums in.
type Source struct {
	// Browser lists the source's albums and their tracks.
	Browser sources.Browser
	// Key is the source's key, such as "local".
	Key string
	// Name is the source's display name, such as "Local".
	Name string
	// Sorts are the orders the source lists albums in, in the sort menu's order, or none for
	// recently added alone.
	Sorts []media.AlbumSort
}

// Artist is the artist whose albums the Albums view lists, on the active source.
type Artist struct {
	// Ref is the artist's Ref on the active source, for [media.AlbumQuery], or "" while the view
	// lists every album.
	Ref string
	// Name is the artist's display name, which the breadcrumb ends with.
	Name string
}

// Lineup is the part of the source set the Albums view lists under: the generation of the active
// source's requests, a new one when the order changes, and the status and the count the outcome
// of a request gives a source.
type Lineup interface {
	// Generation returns the context and number of the current generation.
	Generation() (context.Context, uint64)
	// Bump starts a new generation and cancels the requests of the current one.
	Bump()
	// Report sets the status of a source from the outcome of a call made in a generation.
	Report(gen uint64, key string, err error)
	// Tallied records how many albums a source lists, once a listing of every album has told.
	Tallied(key string, total int)
}

// Controls is the part of the playback controller the Albums view's keys drive.
type Controls interface {
	// Add appends items to the queue.
	Add(ctx context.Context, items []playback.Item) error
}

// Deps is what the Albums view lists from and drives outside itself.
type Deps struct {
	// Lineup holds the generation of the active source's requests.
	Lineup Lineup
	// Ctrl receives the add commands.
	Ctrl Controls
	// Active returns the active source, or nil when there is none.
	Active func() *Source
	// Favorites returns what lists the favorite albums of the source with key, whose albums
	// browser lists, for Favorites only, or is nil while gofi keeps no favorites.
	Favorites func(browser sources.Browser, key string) sources.Browser
	// Now reads the clock, which the added times count from.
	Now func() time.Time
	// Load turns a load of what a key acts on into a command that runs outside the update loop:
	// items loads the tracks as queue items, and act hands them to the controller. The command
	// reports how both went for the source with key in generation gen, so the outcome sets the
	// source's status.
	Load func(
		key string, gen uint64, items func(ctx context.Context) ([]playback.Item, error),
		act func(ctx context.Context, items []playback.Item) error,
	) tea.Cmd
	// Log receives the failures to load a page.
	Log *zerolog.Logger
}

// State is the state of the Albums view: the albums of the active source that have loaded, the
// cursor and the scroll position, the cover grid, the order of the listing and the artist filter.
// The pages load under the source set's generation, so a source switch, a refresh or a new order
// cancels the requests made before it.
//
// It holds no lock, so only the update loop may use it.
type State struct {
	// deps is what the view lists from and drives.
	deps Deps
	// albums holds the albums that have loaded: the albums of the active source in the order in
	// use, or the favorite albums alone, or the albums of one artist while the filter is set.
	albums *paging.Window[media.Album]
	// artist is the artist whose albums the view lists, or the zero filter for every album.
	artist Artist
	// source is the display name of the listed source, such as "Local".
	source string
	// held is the Ref of the album the cursor goes back to once its row loads, after a scan listed
	// the local files again, or "" when the cursor stays where it is.
	held string
	// order is the order of the listing and the orders the active source offers.
	order order
	// grid is the cover grid, which shows in place of the list while it is on.
	grid Grid
	// list is the cursor and scroll position of the list.
	list paging.Position
	// rows is how many rows the list shows at once, or 0 before the first resize.
	rows int
}

// New returns the Albums view with nothing listed, in the session's default orders: recently
// added for every album, and year for an artist's albums, as the Albums boards show them.
//
// Parameters:
//   - deps: the source set, whose active source the view lists, the controller a and A drive,
//     the favorites Favorites only lists, the clock, how its loads run, and where the failures
//     to load go.
//
// Returns:
//   - *State: the view.
func New(deps Deps) *State {
	return &State{
		deps:   deps,
		albums: paging.NewWindow[media.Album](paging.DefaultPageSize),
		artist: Artist{Ref: "", Name: ""},
		source: "",
		held:   "",
		order:  newOrder(),
		grid:   NewGrid(),
		list:   paging.Position{Cursor: 0, Offset: 0},
		rows:   0,
	}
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
// scan listed the local files again: the cursor goes back to its album once the album's row
// loads. The caller starts a new generation and loads.
func (s *State) Relist() {
	held := ""
	if album, ok := s.albums.Row(s.list.Cursor); ok {
		held = album.Ref
	}

	s.albums.Reset()

	s.held = held
}

// Resize takes how many rows the list shows, keeping the cursor in view, and the size of the panel
// the grid draws in. The caller loads the albums the larger list may now show.
//
// Parameters:
//   - rows: how many rows the list shows.
//   - width: the width of the main panel, including its border.
//   - height: the height of the main panel, including its border.
func (s *State) Resize(rows, width, height int) {
	s.rows = max(rows, 0)
	s.follow()
	s.grid.Fit(width, height)
}

// Show lists the active source from its first album: it names it, offers its album orders in
// the sort menu, and empties the albums, the cursor and the scroll position. The caller loads.
func (s *State) Show() {
	src := s.deps.Active()
	if src == nil {
		src = &Source{Browser: nil, Key: "", Name: "", Sorts: nil}
	}

	s.source = src.Name
	s.order.offer(src.Sorts)
	s.albums.Reset()

	s.list = paging.Position{Cursor: 0, Offset: 0}
	s.held = ""
}

// count returns how many albums the listing holds as far as it knows.
//
// Returns:
//   - int: the albums.
func (s *State) count() int {
	length, _ := s.albums.Length()

	return length
}

// follow keeps the cursor within the albums known so far and scrolls the list to show it.
func (s *State) follow() {
	s.list.Cursor = max(min(s.list.Cursor, s.count()-1), 0)
	s.list.Offset = paging.Scrolled(s.list.Offset, s.list.Cursor, s.rows, s.albums.Bound())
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

	s.list.Cursor = index
	s.held = ""
}

// listsFavorites reports whether the view lists the active source's favorite albums alone.
//
// Returns:
//   - bool: whether it does.
func (s *State) listsFavorites() bool {
	return s.order.favoritesOnly(s.artist, s.deps.Favorites != nil)
}
