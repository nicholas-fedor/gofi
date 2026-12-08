// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artists

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/components/list"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/artists/adding"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// pane is one column of the Artists view.
type pane int

// pick is the row of a column whose listing the next column shows, with the requests made for
// it. An example is the artist whose albums the Albums column lists. Each pick counts as a new
// one, even a pick of the same row. That lets the view drop the answers to the requests of an
// earlier pick.
type pick struct {
	// ctx bounds the requests made for the pick, or is nil before the first pick. It ends when
	// another pick or a drop replaces the pick.
	ctx context.Context //nolint:containedctx // The requests for one pick stop together when the next one starts.
	// cancel ends ctx, or is nil while nothing is picked.
	cancel context.CancelFunc
	// ref is the Ref of the picked row, or "" while nothing is picked.
	ref string
	// seq counts the picks and drops. Each answer has the count of the pick it is for.
	seq uint64
}

// State is the state of the Artists view: the artists of the active source, the albums of the
// artist under the artist cursor, and the tracks of the album under the album cursor. The
// artists load page by page under the lineup's generation. The albums and the tracks follow
// the cursors, each under a pick of its own. Moving a cursor replaces a pick, which cancels the
// requests of the pick before it and leaves the generation alone.
//
// It holds no lock, so only the update loop may use it.
type State struct {
	// browser is the browser of the listed source, or nil before the view first opens.
	browser source.Browser
	// tracksErr is why the picked album's tracks could not be loaded, or nil.
	tracksErr error
	// rt is the view's access to the sources, the player and the TUI.
	rt *view.Runtime
	// albumOrder returns the order of one artist's albums as the Albums tab's sort menu keeps it.
	// The Albums column lists in that order.
	albumOrder func() catalog.AlbumSort
	// add is the add of an artist's albums to the queue.
	add *adding.State
	// artists lists the artists of the listed source, in the order chosen, under the lineup's
	// generation. Its key and generation are the listed source's, or "" and 0 before the view
	// first opens.
	artists *list.List[catalog.Artist]
	// albums lists the albums of the picked artist, under the artist pick. Its key includes that
	// pick.
	albums *list.List[catalog.Album]
	// source is the display name of the listed source, such as "Local".
	source string
	// artist is the artist whose albums the Albums column lists.
	artist pick
	// album is the album whose tracks the Tracks column lists.
	album pick
	// pickers is the source and sort pickers in the panel's top border, with the menu one of them
	// shows.
	pickers menu.Pickers
	// tracks holds the tracks of the picked album, in disc and track order.
	tracks []catalog.Track
	// order is the order the artists list in, which stays for the session, and the orders the
	// source offers.
	order menu.Order[catalog.ArtistSort]
	// trackList is the cursor and scroll position of the Tracks column.
	trackList paging.Position
	// paging is how the listed source's listings load.
	paging catalog.Paging
	// ordered is the order the Albums column lists the picked artist's albums in.
	ordered catalog.AlbumSort
	// rows is how many list rows each column shows.
	rows int
	// focus is the column the keys move in.
	focus pane
	// tracksDone reports whether the picked album's tracks have loaded or failed.
	tracksDone bool
}

// The columns of the Artists view, left to right.
const (
	// paneArtists lists the artists of the source.
	paneArtists pane = iota + 1
	// paneAlbums lists the albums of the artist under the artist cursor.
	paneAlbums
	// paneTracks lists the tracks of the album under the album cursor.
	paneTracks
)

// The Artists view is a tab's view.
var _ view.View = (*State)(nil)

// New returns an Artists view that lists no source until it is opened.
//
// Parameters:
//   - rt: the lineup, whose active source the view lists, the player the play and add keys
//     drive, and how the view's calls and loads run.
//   - order: the order of one artist's albums, as the Albums tab's sort menu keeps it.
//
// Returns:
//   - *State: the view, with the Artists column in focus.
func New(rt *view.Runtime, order func() catalog.AlbumSort) *State {
	state := &State{
		rt: rt, albumOrder: order, browser: nil, paging: catalog.Paging{Rows: 0, Local: false},
		add: adding.New(rt.Lineup, rt.Player), tracksErr: nil,
		artists: list.New(func(page list.PageMsg[catalog.Artist]) tea.Msg { return pageMsg{PageMsg: page} }),
		albums:  list.New(func(page list.PageMsg[catalog.Album]) tea.Msg { return albumsMsg{PageMsg: page} }),
		artist:  pick{ctx: nil, cancel: nil, ref: "", seq: 0}, album: pick{ctx: nil, cancel: nil, ref: "", seq: 0},
		pickers: menu.Pickers{}, order: menu.NewOrder(catalog.ArtistName),
		source: "", tracks: nil, trackList: paging.Position{Cursor: 0, Offset: 0, Free: false}, rows: 0,
		ordered: order(),
		focus:   paneArtists, tracksDone: false,
	}

	state.pickers = menu.NewPickers(view.ActiveSources{Lineup: rt.Lineup}, sorts{state: state})

	return state
}

// Tab returns the Artists tab, which the TUI reads before it builds the view.
//
// The tab finds artists, and the sidebar counts each source's artists while it shows. A new
// generation lists the active source again.
//
// Returns:
//   - view.Tab: the tab.
func Tab() view.Tab {
	return view.Tab{
		Title: title, Icon: style.IconArtists, Find: catalog.KindArtists, Count: sourcelist.CountArtists,
		Number: view.TabArtists, Finds: true, Browses: true,
	}
}

// Crumbs returns the breadcrumb after the app name: the view, then the artist under the
// artist cursor once it has loaded.
//
// Returns:
//   - []string: the parts of the breadcrumb, the last one being the current place.
func (s *State) Crumbs() []string {
	artist, ok := s.artists.Focused()
	if !ok || artist.Name == "" {
		return []string{title}
	}

	return []string{title, artist.Name}
}

// Help returns a group with no entries. Over the view, the help overlay then lists only the
// global groups.
//
// Returns:
//   - keymap.Group: the empty group.
func (s *State) Help() keymap.Group {
	return keymap.Group{Title: "", Entries: nil}
}

// Open lists the active source, with the panel's menus closed. A listing from another source or an
// older generation is dropped first, such as one from before a source switch or a refresh. The
// cursors then go back to the top and the Artists column takes the focus. Otherwise the listing
// stays as it is, but for the picked artist's albums, which list again from the top once the
// Albums tab has chosen another order for one artist's albums. No active source lists nothing.
//
// Returns:
//   - tea.Cmd: the commands for the pages of artists missing around the cursor and for the picked
//     artist's albums in a new order, or nil.
func (s *State) Open() tea.Cmd {
	s.pickers.Close()

	src, ok := s.rt.Lineup.Active()
	if !ok {
		return nil
	}

	if _, gen := s.rt.Lineup.Generation(); gen != s.artists.Gen() || src.Key != s.artists.Key() {
		s.reset(&src, gen)
	}

	// The Albums tab chose another order for one artist's albums while this view was away.
	if s.artist.ref != "" && s.ordered != s.albumOrder() {
		return tea.Batch(s.loadArtists(), s.listAlbums())
	}

	return s.loadArtists()
}

// Resize takes the panel the view draws in and keeps the cursors in view. It asks for the pages
// the taller columns may now show. An empty panel closes the source menu.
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

	s.rows = max(rowsIn(area.Height), 0)

	s.artists.Resize(s.rows)
	s.albums.Resize(s.rows)

	s.trackList.Fit(s.rows, len(s.tracks))

	return tea.Batch(s.loadArtists(), s.loadAlbums())
}

// clearTracks empties the Tracks column for a new album pick.
func (s *State) clearTracks() {
	s.tracks, s.tracksErr, s.tracksDone = nil, nil, false
	s.trackList = paging.Position{Cursor: 0, Offset: 0, Free: false}
}

// live reports whether an answer belongs to the listing the view shows, which must still be
// the lineup's current generation.
//
// Parameters:
//   - gen: the generation the answer was asked for in.
//   - key: the key of the source the answer came from.
//
// Returns:
//   - bool: whether the answer counts.
func (s *State) live(gen uint64, key string) bool {
	if _, current := s.rt.Lineup.Generation(); s.artists.Gen() != current {
		return false
	}

	return gen == s.artists.Gen() && key == s.artists.Key()
}

// reset drops the listing and lists a source from the top in the lineup's generation, with the
// Artists column in focus. The picks are dropped, which cancels their requests.
//
// Parameters:
//   - src: the source to list.
//   - gen: the lineup's generation.
func (s *State) reset(src *source.Connection, gen uint64) {
	s.artist.drop()
	s.album.drop()
	s.order.Offer(src.ArtistSorts, src.ArtistSorts)
	s.artists.Reset(src.Key, gen, artistPager(src.Artists, s.order.InUse(), s.order.Reversed()), src.Paging)
	s.albums.Reset(pickKey(src.Key, s.artist.seq), gen, nil, src.Paging)
	s.clearTracks()

	s.browser, s.source, s.paging = src.Browser, src.Name, src.Paging
	s.focus = paneArtists
}

// unlisted reports whether the listed source cannot list its artists.
//
// Returns:
//   - bool: whether the view has opened on a source that is no [source.ArtistBrowser].
func (s *State) unlisted() bool {
	return s.artists.Gen() != 0 && !s.artists.Lists()
}

// visible returns where the cursor and the first visible row of a column are for a column that
// shows visible rows, scrolled to show the cursor. It changes nothing.
//
// Parameters:
//   - pane: the column.
//   - visible: how many rows the column shows.
//
// Returns:
//   - paging.Position: the cursor and the first visible row.
func (s *State) visible(pane pane, visible int) paging.Position {
	switch pane {
	case paneArtists:
		return s.artists.Visible(visible)
	case paneAlbums:
		return s.albums.Visible(visible)
	default:
		return paging.Position{
			Cursor: s.trackList.Cursor,
			Offset: s.trackList.Shown(visible, len(s.tracks)),
			Free:   s.trackList.Free,
		}
	}
}

// choose picks ref in place of the current pick, which it drops. A pick of a row derives its
// requests' context from parent.
//
// Parameters:
//   - parent: the context of the requests for the pick, such as the generation's.
//   - ref: the Ref of the picked row, or "" to pick nothing.
func (p *pick) choose(parent context.Context, ref string) {
	p.drop()

	if ref == "" {
		return
	}

	p.ref = ref
	//nolint:fatcontext // Each pick derives from the parent it is given, never from the pick before it.
	p.ctx, p.cancel = context.WithCancel(parent)
}

// drop picks nothing and cancels the requests of the current pick. It counts a new pick, and the
// answers to the current pick are then dropped when they arrive. The ended context is kept until
// the next pick.
func (p *pick) drop() {
	if p.cancel != nil {
		p.cancel()
	}

	p.cancel, p.ref = nil, ""
	p.seq++
}

// renew keeps the pick and gives its requests a new context, after the one they had ended. A pick
// of nothing stays as it is.
//
// Parameters:
//   - parent: the context of the requests for the pick, such as the generation's.
func (p *pick) renew(parent context.Context) {
	if p.ref == "" {
		return
	}

	if p.cancel != nil {
		p.cancel()
	}

	//nolint:fatcontext // Each pick derives from the parent it is given, never from the pick before it.
	p.ctx, p.cancel = context.WithCancel(parent)
}

// rowsIn returns how many list rows each column of the Artists view shows in a panel: the rows
// below the border and the columns' header, less the last inside row, which the columns leave
// free as the board does.
//
// Parameters:
//   - height: the height of the panel, border included.
//
// Returns:
//   - int: the number of rows.
func rowsIn(height int) int {
	return height - style.BorderCells - table.HeaderRows - 1
}
