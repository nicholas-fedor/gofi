// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// artistsLoader loads the tracks of what a key acts on, such as an album, as queue items.
type artistsLoader func(ctx context.Context, browser sources.Browser) ([]playback.Item, error)

// act handles enter, a and A in the column in focus. Enter on an artist moves into its albums,
// enter on an album plays it and enter on a track plays its album from that track. A adds the
// artist's albums, the album, or the album of the track, and a adds the same except that on a
// track it adds just the track.
//
// Parameters:
//   - key: keymap.Enter, keymap.Add, keymap.AddAlbum or keymap.AddAlbumShift.
//
// Returns:
//   - tea.Cmd: the command, or nil when the cursor is on nothing loaded.
func (s *artistsState) act(key string) tea.Cmd {
	switch s.focus {
	case artistsPaneArtists:
		if key == keymap.Enter {
			s.forward()

			return nil
		}

		return s.withArtist(addAll)
	case artistsPaneAlbums:
		if key == keymap.Enter {
			return s.withAlbum(playAll)
		}

		return s.withAlbum(addAll)
	case artistsPaneTracks:
		return s.trackAction(key)
	default:
		return nil
	}
}

// forward moves the focus one column right, when the column there holds a row to land on.
func (s *artistsState) forward() {
	switch s.focus {
	case artistsPaneArtists:
		if length, _ := s.albums.Length(); length > 0 {
			s.focus = artistsPaneAlbums
		}
	case artistsPaneAlbums:
		if len(s.tracks) > 0 {
			s.focus = artistsPaneTracks
		}
	default:
		// The Tracks column is the last.
	}
}

// key handles a key press of the Artists view: the movement keys move the cursor of the column
// in focus, left and right move the focus between the columns, esc moves it back, enter opens
// an artist or plays an album or a track, and a and A add to the queue. The arrows always switch
// columns here, so they never seek.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the key is the view's. Other keys, such as the tab keys, [ and ] or the
//     playback keys, are left to the model, as is esc in the Artists column.
func (s *artistsState) key(key string) (tea.Cmd, bool) {
	switch key {
	case keymap.Left:
		s.focus = max(s.focus-1, artistsPaneArtists)

		return nil, true
	case keymap.Right:
		s.forward()

		return nil, true
	case keymap.Esc:
		if s.focus == artistsPaneArtists {
			return nil, false
		}

		s.focus--

		return nil, true
	case keymap.Enter, keymap.Add, keymap.AddAlbum, keymap.AddAlbumShift:
		return s.act(key), true
	default:
		if !paging.Moves(key) {
			return nil, false
		}

		return s.move(key), true
	}
}

// load runs fn outside the update loop under the root context, and reports how loading and
// the controller call went as a tracksMsg, as the Albums tab does, so the outcome sets the
// source's status.
//
// Parameters:
//   - fn: loads the items.
//   - action: what to do with the items.
//
// Returns:
//   - tea.Cmd: the command.
func (s *artistsState) load(fn artistsLoader, action albumAction) tea.Cmd {
	browser, ctrl, key, gen := s.browser, s.ctrl, s.sourceKey, s.gen

	return s.run(func(ctx context.Context) tea.Msg {
		items, err := fn(ctx, browser)
		if err != nil {
			return tracksMsg{loadErr: err, playErr: nil, key: key, gen: gen, playlist: false}
		}

		return tracksMsg{loadErr: nil, playErr: action(ctx, ctrl, items), key: key, gen: gen, playlist: false}
	})
}

// move moves the cursor of the column in focus for a movement key, then asks for the pages the
// column may now show and picks the row under the cursor.
//
// Parameters:
//   - key: the movement key.
//
// Returns:
//   - tea.Cmd: the commands for the missing pages and the new pick, or nil.
func (s *artistsState) move(key string) tea.Cmd {
	switch s.focus {
	case artistsPaneArtists:
		length, _ := s.artists.Length()

		s.artistList = artistsMoved(s.artistList, length, s.rows, key)

		return tea.Batch(s.loadArtists(), s.pickArtist())
	case artistsPaneAlbums:
		length, _ := s.albums.Length()

		s.albumList = artistsMoved(s.albumList, length, s.rows, key)

		return tea.Batch(s.loadAlbums(), s.pickAlbum())
	case artistsPaneTracks:
		s.trackList = artistsMoved(s.trackList, len(s.tracks), s.rows, key)

		return nil
	default:
		return nil
	}
}

// trackAction handles enter, a and A in the Tracks column: enter replaces the queue with the
// album and plays it from the track under the cursor, a adds the track, and A adds the album.
//
// Parameters:
//   - key: keymap.Enter, keymap.Add, keymap.AddAlbum or keymap.AddAlbumShift.
//
// Returns:
//   - tea.Cmd: the controller command, or nil when no track has loaded.
func (s *artistsState) trackAction(key string) tea.Cmd {
	if s.trackList.Cursor >= len(s.tracks) {
		return nil
	}

	items, ctrl, start := albumQueue(s.tracks), s.ctrl, s.trackList.Cursor

	switch key {
	case keymap.Enter:
		return s.call(func(ctx context.Context) error {
			err := ctrl.Play(ctx, items, start)
			if err != nil {
				return fmt.Errorf("play: %w", err)
			}

			return nil
		})
	case keymap.Add:
		return s.call(func(ctx context.Context) error { return addAll(ctx, ctrl, items[start:start+1]) })
	default:
		return s.call(func(ctx context.Context) error { return addAll(ctx, ctrl, items) })
	}
}

// withAlbum loads the tracks of the album under the album cursor and hands them to action.
//
// Parameters:
//   - action: what to do with the tracks.
//
// Returns:
//   - tea.Cmd: the command, or nil when the cursor is on no loaded album.
func (s *artistsState) withAlbum(action albumAction) tea.Cmd {
	album, ok := s.albums.Row(s.albumList.Cursor)
	if !ok || album.Ref == "" {
		return nil
	}

	return s.load(func(ctx context.Context, browser sources.Browser) ([]playback.Item, error) {
		return albumItems(ctx, browser, album.Ref)
	}, action)
}

// withArtist loads every track of the artist under the artist cursor and hands them to action,
// its albums in the order the Albums column lists them.
//
// Parameters:
//   - action: what to do with the tracks.
//
// Returns:
//   - tea.Cmd: the command, or nil when the cursor is on no loaded artist.
func (s *artistsState) withArtist(action albumAction) tea.Cmd {
	artist, ok := s.artists.Row(s.artistList.Cursor)
	if !ok || artist.Ref == "" {
		return nil
	}

	order := s.sort.artistOrder()

	return s.load(func(ctx context.Context, browser sources.Browser) ([]playback.Item, error) {
		return artistsAllItems(ctx, browser, artist.Ref, order)
	}, action)
}

// artistsMoved returns where a column's cursor and scroll position go for a movement key.
//
// Parameters:
//   - pos: the cursor and scroll position.
//   - length: how many rows the column holds.
//   - rows: how many rows it shows, which page up and page down move by.
//   - key: the movement key.
//
// Returns:
//   - paging.Position: the new cursor and scroll position.
func artistsMoved(pos paging.Position, length, rows int, key string) paging.Position {
	pos.Cursor = paging.Moved(pos.Cursor, length, rows, key)
	pos.Offset = paging.Scrolled(pos.Offset, pos.Cursor, rows, length)

	return pos
}
