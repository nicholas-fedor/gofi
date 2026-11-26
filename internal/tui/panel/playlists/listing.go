// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"fmt"
	"iter"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/grid"
	"github.com/nicholas-fedor/gofi/internal/tui/components/list"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// sorts is the sort side of the Playlists view's pickers.
//
// Its menu offers the orders the listed source offers, its default first. It offers nothing while
// the playlist detail shows.
type sorts struct {
	// state is the view.
	state *State
}

// The Playlists view's orders serve its pickers.
var _ menu.Sorts = sorts{state: nil}

// Art returns the art tiles the view shows in area: the cover of the playlist detail while it
// shows, or else the covers of the grid's cards while the grid shows.
//
// Parameters:
//   - area: the main panel, border included.
//
// Returns:
//   - []artwork.Want: the tiles, or nil while the list shows.
func (s *State) Art(area layout.Rect) []artwork.Want {
	if s.detail != nil {
		return s.detail.Art()
	}

	if !s.GridOn() {
		return nil
	}

	return grid.Art(s.Shown(area.Width, area.Height))
}

// Close closes the playlist detail, so the listing shows again.
func (s *State) Close() {
	s.detail = nil
}

// Crumbs returns the view's place: its title, then the playlist its detail shows.
//
// Returns:
//   - []string: the place.
func (s *State) Crumbs() []string {
	if opened, ok := s.Opened(); ok && s.Detailed() {
		return []string{Title, opened.Title}
	}

	return []string{Title}
}

// Cursor returns where the cursor is in the listing.
//
// Returns:
//   - int: the cursor's row.
func (s *State) Cursor() int {
	return s.playlists.Cursor()
}

// Detailed reports whether the playlist detail shows in place of the listing.
//
// Returns:
//   - bool: whether it does.
func (s *State) Detailed() bool {
	return s.detail != nil
}

// Focused returns the row under the cursor of the playlist detail as the row the shared keys act
// on: a favorite, a play, or a track. The listing has no row the keys act on.
//
// Returns:
//   - view.Row: the row.
//   - bool: whether the cursor is on a loaded row of the detail.
func (s *State) Focused() (view.Row, bool) {
	if s.detail == nil {
		return view.Row{}, false
	}

	focused, ok := s.detail.Row()
	if !ok {
		return view.Row{}, false
	}

	row := view.RowOf(focused.Kind)

	row.Track, row.Favorite, row.Play = focused.Track, focused.Favorite, focused.Play

	return row, true
}

// GridOn reports whether the cover grid shows in place of the list.
//
// Returns:
//   - bool: whether it does.
func (s *State) GridOn() bool {
	return s.grid.On()
}

// Loaded reports whether the playlist detail's tracks have arrived.
//
// Returns:
//   - bool: whether they have, false while no detail shows.
func (s *State) Loaded() bool {
	return s.detail != nil && s.detail.Loaded()
}

// Marked appends the keys of the tracks of the playlist detail that have loaded.
//
// Parameters:
//   - keys: the keys so far.
//
// Returns:
//   - []favorites.Key: keys with the detail's, or keys alone while no detail shows.
func (s *State) Marked(keys []favorites.Key) []favorites.Key {
	return view.TrackKeys(keys, s.Tracks())
}

// Menu reports whether the source or the sort menu shows.
//
// Returns:
//   - bool: whether one does.
func (s *State) Menu() bool {
	return s.pickers.Menu()
}

// Opened returns the playlist the detail shows, as the listing gives its row.
//
// Returns:
//   - catalog.Album: the playlist's row.
//   - bool: whether a detail shows.
func (s *State) Opened() (catalog.Album, bool) {
	if s.detail == nil {
		return catalog.Album{}, false
	}

	return s.detail.Album(), true
}

// Shown returns the playlists of the cards the grid shows in a panel, as the grid lays them out.
// A card whose playlist is still loading is left out.
//
// Parameters:
//   - width: the width of the panel, including its border.
//   - height: the height of the panel, including its border.
//
// Returns:
//   - []catalog.Album: the loaded playlists in view.
func (s *State) Shown(width, height int) []catalog.Album {
	first, cards := s.grid.Span(width, height, s.playlists.Cursor(), s.playlists.Bound())
	shown := make([]catalog.Album, 0, cards)

	for i := first; i < first+cards; i++ {
		if playlist, ok := s.playlists.Row(i); ok {
			shown = append(shown, playlist)
		}
	}

	return shown
}

// SourceKey returns the key of the source the view lists.
//
// Returns:
//   - string: the key, or "" until the view first opens.
func (s *State) SourceKey() string {
	return s.key
}

// SourceName returns the display name of the source the view lists.
//
// Returns:
//   - string: the name, such as "Navidrome", or "" until the view first opens.
func (s *State) SourceName() string {
	return s.source
}

// Tracks returns the tracks of the playlist detail that have loaded.
//
// Returns:
//   - [iter.Seq][catalog.Track]: the tracks, in playlist order, or none while no detail shows.
func (s *State) Tracks() iter.Seq[catalog.Track] {
	if s.detail == nil {
		return slices.Values([]catalog.Track(nil))
	}

	return slices.Values(s.detail.Tracks())
}

// Typing reports whether a field of the view has the focus, which the Playlists view never has,
// since it shows no field.
//
// Returns:
//   - bool: always false.
func (s *State) Typing() bool {
	return false
}

// keepRow gives the open playlist detail the playlist's row as a new listing gives it, such as a
// gofi playlist renamed by a command. So the detail's title and the breadcrumb follow.
func (s *State) keepRow() {
	open := s.detail
	if open == nil {
		return
	}

	ref := open.Album().Ref

	at, ok := s.playlists.Find(func(row *catalog.Album) bool { return row.Ref == ref })
	if !ok {
		return
	}

	if row, ok := s.playlists.Row(at); ok {
		open.SetAlbum(&row)
	}
}

// InUse returns the entry of the order the view lists in, among those its source offers.
//
// Returns:
//   - int: the entry.
func (o sorts) InUse() int {
	return max(slices.Index(o.state.orders(), o.state.inUse()), 0)
}

// Names returns the sort menu's entries: each order the listed source offers, by its name.
//
// The order by count takes the count column's title, Tracks or Videos.
//
// Returns:
//   - []string: the entries, or nil while the playlist detail shows.
func (o sorts) Names() []string {
	state := o.state
	if state.detail != nil {
		return nil
	}

	offered := state.orders()
	names := make([]string, 0, len(offered))

	for _, order := range offered {
		names = append(names, caption.PlaylistSortName(order, countTitle(state.key)))
	}

	return names
}

// Rule returns the entry a rule shows above, which the Playlists view's sort menu has none of.
//
// Returns:
//   - int: always 0, for no rule.
func (o sorts) Rule() int {
	return 0
}

// Sort chooses the order of an entry, which stays for the session.
//
// When the order in use changes, the view lists its source again from the top in a new
// generation, as a source switch does.
//
// Parameters:
//   - at: the entry chosen.
//
// Returns:
//   - tea.Cmd: the commands for the first pages in the new order, or nil when the order in use
//     stays the same or no entry is at at.
func (o sorts) Sort(at int) tea.Cmd {
	state, offered := o.state, o.state.orders()
	if at >= len(offered) {
		return nil
	}

	src, ok := state.sourceOf(state.key)
	before := state.orderOf(&src)

	state.chosen = offered[at]

	if !ok || state.orderOf(&src) == before {
		return nil
	}

	state.show(&src)

	return state.Load()
}

// inUse returns the order the view lists its source's playlists in.
//
// Returns:
//   - catalog.PlaylistSort: the order, as [State.orderOf] gives it for the source listed.
func (s *State) inUse() catalog.PlaylistSort {
	src, _ := s.sourceOf(s.key)

	return s.orderOf(&src)
}

// orderOf returns the order a source lists its playlists in: the order chosen when the source
// offers it, and its default otherwise.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - catalog.PlaylistSort: the order.
func (s *State) orderOf(src *Source) catalog.PlaylistSort {
	return catalog.SupportedPlaylistSort(src.Sorts, s.chosen)
}

// orders returns the orders the listed source offers, in menu order.
//
// Returns:
//   - []catalog.PlaylistSort: the orders, in a new slice.
func (s *State) orders() []catalog.PlaylistSort {
	src, _ := s.sourceOf(s.key)

	return catalog.OfferedPlaylistSorts(src.Sorts)
}

// AlbumOf returns the row the Playlists view and the playlist detail show a playlist as: its
// title, its owner in the artist's place, and its track or video count and length in the album's.
//
// Parameters:
//   - playlist: the playlist.
//
// Returns:
//   - catalog.Album: the row, whose Source and Ref are the playlist's.
func AlbumOf(playlist *catalog.Playlist) catalog.Album {
	return catalog.Album{
		Added: time.Time{}, Source: playlist.Source, Ref: playlist.Ref, Title: playlist.Title, Artist: playlist.Owner,
		Genre: "", Year: 0, Tracks: playlist.Count, Duration: playlist.Duration,
	}
}

// playlistPager returns what asks a source for a page of its playlists in an order, which it gives
// as a page of albums, one row per playlist.
//
// Parameters:
//   - lister: the source's playlists, or nil for a source that lists none.
//   - order: the order, one the source offers.
//
// Returns:
//   - list.Pager[catalog.Album]: the pager, or nil for a source that lists none.
func playlistPager(lister source.PlaylistBrowser, order catalog.PlaylistSort) list.Pager[catalog.Album] {
	if lister == nil {
		return nil
	}

	return func(ctx context.Context, offset, limit int) (catalog.Page[catalog.Album], error) {
		query := catalog.PlaylistQuery{Offset: offset, Limit: limit, Sort: order}

		page, err := lister.Playlists(ctx, query)
		if err != nil {
			return catalog.Page[catalog.Album]{}, fmt.Errorf("load playlists: %w", err)
		}

		rows := make([]catalog.Album, 0, len(page.Items))
		for i := range page.Items {
			rows = append(rows, AlbumOf(&page.Items[i]))
		}

		return catalog.Page[catalog.Album]{Items: rows, Total: page.Total}, nil
	}
}
