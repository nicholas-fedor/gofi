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

	focused, ok := part.Focused()
	if !ok {
		return cmd
	}

	p.context.Open(focused.Title(), append(own, p.sharedEntries(&focused)...), p.places(&focused), col, row)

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

// places returns the entries of a track's context menu that go somewhere from it: its album and
// its artist on its source. Each shows where the track names its ref and the TUI lists the source.
//
// Parameters:
//   - row: the row.
//
// Returns:
//   - []menu.ContextItem: the entries, or none.
func (p *Panel) places(row *view.Row) []menu.ContextItem {
	track := &row.Track
	if track.Ref == "" || !p.sources.Lists(track.Source) {
		return nil
	}

	var places []menu.ContextItem

	if track.Album != "" && track.AlbumRef != "" {
		album := catalog.Album{
			Added: time.Time{}, Source: track.Source, Ref: track.AlbumRef, Title: track.Album, Artist: track.Artist,
			ArtistRef: track.ArtistRef, Genre: "", Year: track.Year, Tracks: 0, Duration: 0,
		}

		places = append(places, menu.ContextItem{
			Ask: view.OpenAlbumMsg{Album: album}, Label: caption.GoToAlbumLabel, Key: "",
		})
	}

	if track.ArtistRef != "" {
		artist := catalog.Artist{Source: track.Source, Ref: track.ArtistRef, Name: track.Artist, Albums: 0}

		places = append(places, menu.ContextItem{
			Ask: view.OpenArtistMsg{Artist: artist}, Label: caption.GoToArtistLabel, Key: "",
		})
	}

	return places
}

// sharedEntries returns the entries of a track's context menu that the shared keys act with: Add
// to playlist…, and Favorite, or Unfavorite on a favorite, while gofi keeps favorites.
//
// Parameters:
//   - row: the row.
//
// Returns:
//   - []menu.ContextItem: the entries, or none for a row of any other kind.
func (p *Panel) sharedEntries(row *view.Row) []menu.ContextItem {
	if row.Kind != favorites.KindTrack || row.Track.Ref == "" {
		return nil
	}

	entries := []menu.ContextItem{{Ask: nil, Label: caption.AddToPlaylistLabel, Key: keymap.AddTo}}

	if p.lookup != nil {
		favorite := menu.ContextItem{Ask: nil, Label: caption.FavoriteLabel, Key: keymap.Favorite}
		if p.marks.Track(&row.Track) {
			favorite.Label = caption.UnfavoriteLabel
		}

		entries = append(entries, favorite)
	}

	return entries
}
