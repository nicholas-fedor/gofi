// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"fmt"
	"iter"
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/components/grid"
	"github.com/nicholas-fedor/gofi/internal/tui/components/list"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
)

// Row is the row under the cursor of the playlist detail, which the favorite and add to playlist
// keys act on: a favorite of Favorites, a play of Recently played, or a track.
type Row struct {
	// Favorite is the row of Favorites, or nil.
	Favorite *favorites.Favorite
	// Play is the row of Recently played, or nil.
	Play *history.Play
	// Track is the row's track.
	Track catalog.Track
	// Kind is what the row is.
	Kind favorites.Kind
}

// Art returns the art tiles the view shows in area: the cover of the playlist detail while it
// shows, or else the covers of the grid's cards while the grid shows.
//
// Parameters:
//   - area: the main panel, border included.
//
// Returns:
//   - []artwork.Want: the tiles, or nil while the list shows.
func (s *State) Art(area layout.Rect) []artwork.Want {
	if opened, ok := s.Opened(); ok && s.Detailed() {
		return []artwork.Want{detail.Art(&opened)}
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
//   - panel.Row: the row.
//   - bool: whether the cursor is on a loaded row of the detail.
func (s *State) Focused() (panel.Row, bool) {
	focused, ok := s.detailRow()
	if !ok {
		return panel.Row{}, false
	}

	row := panel.RowOf(focused.Kind)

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
	return s.detail != nil && s.detail.list.Loaded
}

// Marked appends the keys of the tracks of the playlist detail that have loaded.
//
// Parameters:
//   - keys: the keys so far.
//
// Returns:
//   - []favorites.Key: keys with the detail's, or keys alone while no detail shows.
func (s *State) Marked(keys []favorites.Key) []favorites.Key {
	return panel.TrackKeys(keys, s.Tracks())
}

// Menu reports whether the source menu shows.
//
// Returns:
//   - bool: whether it does.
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

	return s.detail.album, true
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

	return slices.Values(s.detail.list.Tracks)
}

// Typing reports whether a field of the view has the focus, which the Playlists view never has, since
// it shows no field.
//
// Returns:
//   - bool: always false.
func (s *State) Typing() bool {
	return false
}

// detailRow returns the row under the cursor of the playlist detail.
//
// Returns:
//   - Row: the row.
//   - bool: whether the cursor is on a loaded row of the detail.
func (s *State) detailRow() (Row, bool) {
	none := Row{Favorite: nil, Play: nil, Track: catalog.Track{}, Kind: favorites.AnyKind}

	if s.detail == nil {
		return none, false
	}

	open := s.detail
	at := open.list.Pos.Cursor

	if at >= len(open.list.Tracks) {
		return none, false
	}

	row := Row{Favorite: nil, Play: nil, Track: open.list.Tracks[at], Kind: favorites.KindTrack}

	switch open.builtin() {
	case library.FavoritesRef:
		if at < len(open.favorites) {
			row.Favorite, row.Kind = &open.favorites[at], open.favorites[at].Kind
		}
	case library.RecentRef:
		if at < len(open.plays.Plays) {
			row.Play = &open.plays.Plays[at]
			if row.Play.Source == source.RadioKey {
				row.Kind = favorites.KindStation
			}
		}
	default:
		// The row is a track of the playlist.
	}

	return row, true
}

// keepRow gives the open playlist detail the playlist's row as a new listing gives it, such as a
// gofi playlist renamed by a command. So the detail's title and the breadcrumb follow.
func (s *State) keepRow() {
	open := s.detail
	if open == nil {
		return
	}

	at, ok := s.playlists.Find(func(row *catalog.Album) bool { return row.Ref == open.album.Ref })
	if !ok {
		return
	}

	if row, ok := s.playlists.Row(at); ok {
		open.album = row
	}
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

// playlistPager returns what asks a source for a page of its playlists, which it gives as a page
// of albums, one row per playlist.
//
// Parameters:
//   - lister: the source's playlists, or nil for a source that lists none.
//
// Returns:
//   - list.Pager[catalog.Album]: the pager, or nil for a source that lists none.
func playlistPager(lister source.PlaylistBrowser) list.Pager[catalog.Album] {
	if lister == nil {
		return nil
	}

	return func(ctx context.Context, offset, limit int) (catalog.Page[catalog.Album], error) {
		page, err := lister.Playlists(ctx, catalog.ListQuery{Offset: offset, Limit: limit})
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
