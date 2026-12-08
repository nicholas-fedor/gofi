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

	if !s.grid.On() {
		return nil
	}

	return s.grid.Art(s.playlists, area)
}

// Crumbs returns the view's place: its title, then the playlist its detail shows.
//
// Returns:
//   - []string: the place.
func (s *State) Crumbs() []string {
	if opened, ok := s.opened(); ok && s.detailed() {
		return []string{title, opened.Title}
	}

	return []string{title}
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

	return s.detail.Focused()
}

// Marked appends the keys of the tracks of the playlist detail that have loaded.
//
// Parameters:
//   - keys: the keys so far.
//
// Returns:
//   - []favorites.Key: keys with the detail's, or keys alone while no detail shows.
func (s *State) Marked(keys []favorites.Key) []favorites.Key {
	return view.TrackKeys(keys, s.tracks())
}

// Picked returns the rows the user picked in the playlist detail, which the shared keys act on.
//
// Returns:
//   - []view.Row: the rows, or nil while the detail shows none picked or the list of playlists
//     shows.
func (s *State) Picked() []view.Row {
	if s.detail == nil {
		return nil
	}

	return s.detail.Picked()
}

// Menu reports whether the source or the sort menu shows.
//
// Returns:
//   - bool: whether one does.
func (s *State) Menu() bool {
	return s.pickers.Menu()
}

// SourceKey returns the key of the source the view lists.
//
// Returns:
//   - string: the key, or "" until the view first opens.
func (s *State) SourceKey() string {
	return s.key
}

// Typing reports whether a field of the view has the focus, which the Playlists view never has,
// since it shows no field.
//
// Returns:
//   - bool: always false.
func (s *State) Typing() bool {
	return false
}

// close closes the playlist detail, which shows the listing again.
func (s *State) close() {
	s.detail = nil
}

// detailed reports whether the playlist detail shows in place of the listing.
//
// Returns:
//   - bool: whether it does.
func (s *State) detailed() bool {
	return s.detail != nil
}

// loaded reports whether the playlist detail's tracks have arrived.
//
// Returns:
//   - bool: whether they have, false while no detail shows.
func (s *State) loaded() bool {
	return s.detail != nil && s.detail.Loaded()
}

// opened returns the playlist the detail shows, as the listing gives its row.
//
// Returns:
//   - catalog.Album: the playlist's row.
//   - bool: whether a detail shows.
func (s *State) opened() (catalog.Album, bool) {
	if s.detail == nil {
		return catalog.Album{}, false
	}

	return s.detail.Album(), true
}

// tracks returns the tracks of the playlist detail that have loaded.
//
// Returns:
//   - [iter.Seq][catalog.Track]: the tracks, in playlist order, or none while no detail shows.
func (s *State) tracks() iter.Seq[catalog.Track] {
	if s.detail == nil {
		return slices.Values([]catalog.Track(nil))
	}

	return slices.Values(s.detail.Tracks())
}

// keepRow gives the open playlist detail the playlist's row as a new listing gives it, such as a
// gofi playlist renamed by a command. The detail's title and the breadcrumb then follow the new
// row.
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
	return max(slices.Index(o.state.order.Menu(), o.state.order.InUse()), 0)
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

	offered := state.order.Menu()
	names := make([]string, 0, len(offered))

	for _, order := range offered {
		names = append(names, caption.PlaylistSortName(order, countTitle(state.key, state.deps.Kinds)))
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

// Sort chooses the order of an entry, which stays for the session. Choosing the order in use
// again runs it the other way, where the source lists it so, and another order runs its own way
// first.
//
// When the order in use or its direction changes, the view lists its source again from the top in
// a new generation, as a source switch does.
//
// Parameters:
//   - at: the entry chosen.
//
// Returns:
//   - tea.Cmd: the commands for the first pages in the new order, or nil when the order in use
//     stays the same or the menu has no such entry.
func (o sorts) Sort(at int) tea.Cmd {
	offered := o.state.order.Menu()
	if at >= len(offered) {
		return nil
	}

	return o.state.sortBy(offered[at])
}

// sortBy chooses the order the view lists its source's playlists in, as the sort menu and a click
// on a column's title do.
//
// Parameters:
//   - chosen: the order chosen.
//
// Returns:
//   - tea.Cmd: the commands for the first pages in the new order, or nil when the listing stays
//     the same.
func (s *State) sortBy(chosen catalog.PlaylistSort) tea.Cmd {
	src, ok := s.sourceOf(s.key)
	if !s.order.Choose(chosen) || !ok {
		return nil
	}

	s.show(&src)

	return s.load()
}

// pagerOf returns what asks a source for a page of its playlists in the order the view chose,
// and takes the orders the source offers.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - list.Pager[catalog.Album]: the pager, or nil for a source that lists none.
func (s *State) pagerOf(src *listedSource) list.Pager[catalog.Album] {
	offered := catalog.OfferedPlaylistSorts(src.Sorts)
	s.order.Offer(offered, catalog.ReversiblePlaylistSorts(offered))

	return playlistPager(src.Lists, s.order.InUse(), s.order.Reversed())
}

// albumOf returns the row the Playlists view and the playlist detail show a playlist as: its
// title, its owner in the artist's place, and its track or video count and length in the album's.
//
// Parameters:
//   - playlist: the playlist.
//
// Returns:
//   - catalog.Album: the row, whose Source and Ref are the playlist's.
func albumOf(playlist *catalog.Playlist) catalog.Album {
	return catalog.Album{
		Added: time.Time{}, Source: playlist.Source, Ref: playlist.Ref, Title: playlist.Title, Artist: playlist.Owner,
		ArtistRef: "", Genre: "", Year: 0, Tracks: playlist.Count, Duration: playlist.Duration,
	}
}

// playlistPager returns what asks a source for a page of its playlists in an order, which it gives
// as a page of albums, one row per playlist.
//
// Parameters:
//   - lister: the source's playlists, or nil for a source that lists none.
//   - order: the order, one the source offers.
//   - reversed: whether the order runs the other way.
//
// Returns:
//   - list.Pager[catalog.Album]: the pager, or nil for a source that lists none.
func playlistPager(lister source.PlaylistBrowser, order catalog.PlaylistSort, reversed bool) list.Pager[catalog.Album] {
	if lister == nil {
		return nil
	}

	return func(ctx context.Context, offset, limit int) (catalog.Page[catalog.Album], error) {
		query := catalog.PlaylistQuery{Offset: offset, Limit: limit, Sort: order, Reversed: reversed}

		page, err := lister.Playlists(ctx, query)
		if err != nil {
			return catalog.Page[catalog.Album]{}, fmt.Errorf("load playlists: %w", err)
		}

		rows := make([]catalog.Album, 0, len(page.Items))
		for i := range page.Items {
			rows = append(rows, albumOf(&page.Items[i]))
		}

		return catalog.Page[catalog.Album]{Items: rows, Total: page.Total}, nil
	}
}
