// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Help returns the keys of its own the detail takes, which the help overlay names after the
// global groups. One of the user's playlists takes the keys that edit it, and Favorites takes x,
// which unmarks the favorite under the cursor. Other lists take none of their own.
//
// Returns:
//   - keymap.Group: the group, with no entries for a list that takes none.
func (d *Detail) Help() keymap.Group {
	switch {
	case d.builtin() == library.FavoritesRef:
		return keymap.Group{Title: favoritesHelpTitle, Entries: []keymap.Entry{
			{Caps: keymap.Remove, Text: "remove", Keys: []string{keymap.Remove}},
		}}
	case !d.edits():
		return keymap.Group{Title: "", Entries: nil}
	default:
		return keymap.Group{Title: playlistHelpTitle, Entries: []keymap.Entry{
			{
				Caps: keymap.MoveUp + " " + keymap.MoveDown, Text: "move",
				Keys: []string{keymap.MoveUp, keymap.MoveDown, keymap.MoveUpShift, keymap.MoveDownShift},
			},
			{Caps: keymap.Remove, Text: "remove", Keys: []string{keymap.Remove}},
			{Caps: keymap.Edit, Text: "rename", Keys: []string{keymap.Edit}},
			{
				Caps: keymap.DeletePlaylist, Text: "delete",
				Keys: []string{keymap.DeletePlaylist, keymap.DeletePlaylistShift},
			},
		}}
	}
}

// Key handles a key press of the playlist detail.
//
// First come the keys that pick rows: t, shift and up or down, and esc while rows are picked. Then
// come the keys of gofi's own lists. On one of the user's playlists, they edit it. On
// Favorites and Recently played, enter on a station plays it, and on Favorites enter on an album
// or an artist asks to open it and x unmarks the favorite under the cursor. Then enter plays the
// playlist from the track under the cursor. a adds that track to the queue, and A adds the whole
// playlist. The list keys move the cursor. Every other key is the caller's, such as esc, the
// playback keys and the tab keys.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - tea.Cmd: the command the key starts, such as the play command, or nil.
//   - bool: whether the key was the detail's to handle.
func (d *Detail) Key(key string) (tea.Cmd, bool) {
	if d.list.SelectKey(key) {
		return nil, true
	}

	if cmd, ok := d.detailKey(key); ok {
		return cmd, true
	}

	switch key {
	case keymap.Enter:
		return d.play(), true
	case keymap.Add:
		return d.EnqueueTrack(view.AddToQueue), true
	case keymap.AddAlbum, keymap.AddAlbumShift:
		return d.addAlbum(), true
	default:
		return nil, d.list.Move(key)
	}
}

// builtinKey handles the keys of Favorites and Recently played that a detail's own keys leave.
//
// Enter on a station plays it. On Favorites, enter on an album or an artist asks to open it on
// its source, and x asks to unmark the favorites the user picked, or the one under the cursor, at
// once. Enter on a track plays
// the list's tracks from it, as the detail's own keys do.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the ask, or nil.
//   - bool: whether the key was one of them.
func (d *Detail) builtinKey(key string) (tea.Cmd, bool) {
	if picked := d.Picked(); key == keymap.Remove && len(picked) > 0 {
		return unfavor(picked), true
	}

	row, ok := d.Focused()

	switch {
	case !ok:
		return nil, key == keymap.Remove
	case key == keymap.Remove && row.Favorite != nil:
		return unfavor([]view.Row{row}), true
	case key != keymap.Enter:
		return nil, false
	default:
		return d.openRow(&row)
	}
}

// detailKey handles the keys of a detail of gofi's own lists.
//
// On one of the user's playlists, it takes the keys that edit the playlist. On Favorites and
// Recently played, enter on a station asks to play it. On Favorites, enter on an album or an
// artist asks to open it, and x unmarks the favorite under the cursor.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the key was one of them.
func (d *Detail) detailKey(key string) (tea.Cmd, bool) {
	switch {
	case d.builtin() != "":
		return d.builtinKey(key)
	case !d.edits():
		return nil, false
	default:
		return d.editKey(key)
	}
}

// openRow acts on enter on a row of Favorites or Recently played: a station plays, and an album or
// an artist asks to open on its source.
//
// A track is left to the detail's own keys.
//
// Parameters:
//   - row: the row.
//
// Returns:
//   - tea.Cmd: the play or the ask, or nil.
//   - bool: whether the row is one enter acts on.
func (d *Detail) openRow(row *view.Row) (tea.Cmd, bool) {
	switch {
	case row.Kind == favorites.KindStation && row.Favorite != nil:
		return d.playStation(row.Favorite.Ref), true
	case row.Kind == favorites.KindStation && row.Play != nil:
		return d.playStation(row.Play.Ref), true
	case row.Kind == favorites.KindAlbum:
		return ask.Ask(view.OpenAlbumMsg{Album: row.Favorite.AsAlbum(), Track: ""}), true
	case row.Kind == favorites.KindArtist:
		return ask.Ask(view.OpenArtistMsg{Artist: catalog.Artist{
			Source: row.Favorite.Source, Ref: row.Favorite.Ref, Name: row.Favorite.Title, Albums: 0,
		}}), true
	default:
		return nil, false
	}
}

// playStation plays the station a row of Favorites or Recently played names, found by its ID among
// the stations the user added.
//
// A failure reaches the TUI as the runtime's calls report it.
//
// Parameters:
//   - ref: the station's ID.
//
// Returns:
//   - tea.Cmd: the play, or nil while gofi keeps no stations here.
func (d *Detail) playStation(ref string) tea.Cmd {
	kept, player := d.stations, d.ctrl
	if kept == nil {
		return nil
	}

	return d.call(func(ctx context.Context) error {
		station, err := kept.Find(ctx, ref)
		if err != nil {
			return fmt.Errorf("find station: %w", err)
		}

		item := stations.Item(station.Name, station.URL, station.Codec, station.Kbps)

		err = player.Play(ctx, []queue.Item{item}, 0)
		if err != nil {
			return fmt.Errorf("play station: %w", err)
		}

		return nil
	})
}

// unfavor asks to unmark the favorites of rows of Favorites at once.
//
// Parameters:
//   - rows: the rows. A row that holds no favorite is left out.
//
// Returns:
//   - tea.Cmd: the ask, or nil when no row holds a favorite.
func unfavor(rows []view.Row) tea.Cmd {
	var favs []favorites.Favorite

	for i := range rows {
		if rows[i].Favorite != nil {
			favs = append(favs, *rows[i].Favorite)
		}
	}

	if len(favs) == 0 {
		return nil
	}

	return ask.Ask(view.UnfavorMsg{Favorites: favs})
}
