// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// ContextClick opens the context menu of the zone a right click hit, at the pointer, titled with
// the row it acts on. The view the main panel shows puts its cursor on the row and gives its own
// entries first. The entries the shared keys act with follow, then the places the row goes to. A
// zone with no menu leaves the menu closed.
//
// Parameters:
//   - tag: the tag of the zone the right click hit, or nil for no zone.
//   - col: the pointer's column.
//   - row: the pointer's row.
//
// Returns:
//   - tea.Cmd: what moving the cursor started, or nil.
func (p *Panel) ContextClick(tag any, col, row int) tea.Cmd {
	p.context.Close()

	part := p.cover.ShownPart()
	if part == nil {
		return nil
	}

	own, cmd, ok := part.Context(tag)
	if !ok {
		return cmd
	}

	actions, places := own.Entries, []menu.ContextItem(nil)

	if focused, ok := part.Focused(); ok {
		actions, places = append(actions, p.sharedEntries(&focused)...), p.places(&focused)
	}

	p.context.Open(own.Title, actions, places, col, row)

	return cmd
}

// choose acts on an entry of the context menu: it asks for what the entry names, or for a press
// of its key, which then acts on the row under the cursor.
//
// Parameters:
//   - item: the entry.
//
// Returns:
//   - tea.Cmd: the ask.
func (p *Panel) choose(item *menu.ContextItem) tea.Cmd {
	if item.Ask != nil {
		return ask.Ask(item.Ask)
	}

	return ask.Ask(ask.PressMsg{Key: item.Key})
}

// places returns the entries of a context menu that go somewhere from its row on the row's
// source: a track's album and artist, or an album's artist. Each shows where the row names its ref
// and the TUI lists the source.
//
// Parameters:
//   - row: the row.
//
// Returns:
//   - []menu.ContextItem: the entries, or none for a row of any other kind.
func (p *Panel) places(row *view.Row) []menu.ContextItem {
	album, ok := rowAlbum(row)
	if !ok || !p.sources.Lists(album.Source) {
		return nil
	}

	var places []menu.ContextItem

	if row.Kind == favorites.KindTrack && album.Title != "" && album.Ref != "" {
		places = append(places, menu.ContextItem{
			Ask: view.OpenAlbumMsg{Album: album}, Label: caption.GoToAlbumLabel, Key: "",
		})
	}

	if album.ArtistRef != "" {
		artist := catalog.Artist{Source: album.Source, Ref: album.ArtistRef, Name: album.Artist, Albums: 0}

		places = append(places, menu.ContextItem{
			Ask: view.OpenArtistMsg{Artist: artist}, Label: caption.GoToArtistLabel, Key: "",
		})
	}

	return places
}

// sharedEntries returns the entries of a track's, an album's or an artist's context menu that the
// shared keys act with: Add to playlist… on a track or an album, and Favorite, or Unfavorite on a
// favorite, while gofi keeps favorites.
//
// Parameters:
//   - row: the row.
//
// Returns:
//   - []menu.ContextItem: the entries, or none for a row of any other kind.
func (p *Panel) sharedEntries(row *view.Row) []menu.ContextItem {
	var (
		entries  []menu.ContextItem
		favorite bool
	)

	addTo := menu.ContextItem{Ask: nil, Label: caption.AddToPlaylistLabel, Key: keymap.AddTo}

	switch {
	case row.Kind == favorites.KindTrack && row.Track.Ref != "":
		entries, favorite = append(entries, addTo), p.marks.Track(&row.Track)
	case row.Kind == favorites.KindAlbum && row.Album.Ref != "":
		entries, favorite = append(entries, addTo), p.marks.Album(&row.Album)
	case row.Kind == favorites.KindArtist && row.Artist.Ref != "":
		favorite = p.marks.Artist(&row.Artist)
	default:
		return nil
	}

	if p.lookup != nil {
		label := caption.FavoriteLabel
		if favorite {
			label = caption.UnfavoriteLabel
		}

		entries = append(entries, menu.ContextItem{Ask: nil, Label: label, Key: keymap.Favorite})
	}

	return entries
}

// rowAlbum returns the album a track's or an album's row belongs to, as far as the row knows it.
//
// Parameters:
//   - row: the row.
//
// Returns:
//   - catalog.Album: the album: a track's names its source, its ref, its title and its artist.
//   - bool: whether the row is a track or an album with a ref.
func rowAlbum(row *view.Row) (catalog.Album, bool) {
	switch {
	case row.Kind == favorites.KindTrack && row.Track.Ref != "":
		track := &row.Track

		return catalog.Album{
			Added: time.Time{}, Source: track.Source, Ref: track.AlbumRef, Title: track.Album, Artist: track.Artist,
			ArtistRef: track.ArtistRef, Genre: "", Year: track.Year, Tracks: 0, Duration: 0,
		}, true
	case row.Kind == favorites.KindAlbum && row.Album.Ref != "":
		return row.Album, true
	default:
		return catalog.Album{}, false
	}
}
