// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artists

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// loader loads the tracks of what a key acts on, such as an album, as queue items.
type loader func(ctx context.Context, browser sources.Browser) ([]playback.Item, error)

// actFunc hands the items a key loaded to the controller, such as to play them.
type actFunc func(ctx context.Context, items []playback.Item) error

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
func (s *State) act(key string) tea.Cmd {
	switch s.focus {
	case PaneArtists:
		if key == keymap.Enter {
			s.forward()

			return nil
		}

		return s.withArtist(addAll(s.deps.Ctrl))
	case PaneAlbums:
		if key == keymap.Enter {
			return s.withAlbum(playAll(s.deps.Ctrl))
		}

		return s.withAlbum(addAll(s.deps.Ctrl))
	case PaneTracks:
		return s.trackAction(key)
	default:
		return nil
	}
}

// forward moves the focus one column right, when the column there holds a row to land on.
func (s *State) forward() {
	switch s.focus {
	case PaneArtists:
		if length, _ := s.albums.Length(); length > 0 {
			s.focus = PaneAlbums
		}
	case PaneAlbums:
		if len(s.tracks) > 0 {
			s.focus = PaneTracks
		}
	default:
		// The Tracks column is the last.
	}
}

// Key handles a key press of the Artists view: the movement keys move the cursor of the column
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
func (s *State) Key(key string) (tea.Cmd, bool) {
	switch key {
	case keymap.Left:
		s.focus = max(s.focus-1, PaneArtists)

		return nil, true
	case keymap.Right:
		s.forward()

		return nil, true
	case keymap.Esc:
		if s.focus == PaneArtists {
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

// load runs fn outside the update loop through the caller's load, which reports how loading
// and the controller call went, as the Albums tab does, so the outcome sets the source's status.
//
// Parameters:
//   - fn: loads the items.
//   - act: what to do with the items.
//
// Returns:
//   - tea.Cmd: the command.
func (s *State) load(fn loader, act actFunc) tea.Cmd {
	browser := s.browser

	return s.deps.Load(s.sourceKey, s.gen, func(ctx context.Context) ([]playback.Item, error) {
		return fn(ctx, browser)
	}, act)
}

// move moves the cursor of the column in focus for a movement key, then asks for the pages the
// column may now show and picks the row under the cursor.
//
// Parameters:
//   - key: the movement key.
//
// Returns:
//   - tea.Cmd: the commands for the missing pages and the new pick, or nil.
func (s *State) move(key string) tea.Cmd {
	switch s.focus {
	case PaneArtists:
		length, _ := s.artists.Length()

		s.artistList = moved(s.artistList, length, s.rows, key)

		return tea.Batch(s.loadArtists(), s.pickArtist())
	case PaneAlbums:
		length, _ := s.albums.Length()

		s.albumList = moved(s.albumList, length, s.rows, key)

		return tea.Batch(s.loadAlbums(), s.pickAlbum())
	case PaneTracks:
		s.trackList = moved(s.trackList, len(s.tracks), s.rows, key)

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
func (s *State) trackAction(key string) tea.Cmd {
	if s.trackList.Cursor >= len(s.tracks) {
		return nil
	}

	items, ctrl, start := sources.QueueItems(s.tracks), s.deps.Ctrl, s.trackList.Cursor

	switch key {
	case keymap.Enter:
		return s.deps.Call(func(ctx context.Context) error {
			err := ctrl.Play(ctx, items, start)
			if err != nil {
				return fmt.Errorf("play: %w", err)
			}

			return nil
		})
	case keymap.Add:
		return s.deps.Call(func(ctx context.Context) error { return addAll(ctrl)(ctx, items[start:start+1]) })
	default:
		return s.deps.Call(func(ctx context.Context) error { return addAll(ctrl)(ctx, items) })
	}
}

// withAlbum loads the tracks of the album under the album cursor and hands them to act.
//
// Parameters:
//   - act: what to do with the tracks.
//
// Returns:
//   - tea.Cmd: the command, or nil when the cursor is on no loaded album.
func (s *State) withAlbum(act actFunc) tea.Cmd {
	album, ok := s.albums.Row(s.albumList.Cursor)
	if !ok || album.Ref == "" {
		return nil
	}

	return s.load(func(ctx context.Context, browser sources.Browser) ([]playback.Item, error) {
		return sources.AlbumItems(ctx, browser, album.Ref)
	}, act)
}

// withArtist loads every track of the artist under the artist cursor and hands them to act, its
// albums in the order the Albums column lists them.
//
// Parameters:
//   - act: what to do with the tracks.
//
// Returns:
//   - tea.Cmd: the command, or nil when the cursor is on no loaded artist.
func (s *State) withArtist(act actFunc) tea.Cmd {
	artist, ok := s.artists.Row(s.artistList.Cursor)
	if !ok || artist.Ref == "" {
		return nil
	}

	order := s.deps.Order()

	return s.load(func(ctx context.Context, browser sources.Browser) ([]playback.Item, error) {
		return allItems(ctx, browser, artist.Ref, order)
	}, act)
}

// moved returns where a column's cursor and scroll position go for a movement key.
//
// Parameters:
//   - pos: the cursor and scroll position.
//   - length: how many rows the column holds.
//   - rows: how many rows it shows, which page up and page down move by.
//   - key: the movement key.
//
// Returns:
//   - paging.Position: the new cursor and scroll position.
func moved(pos paging.Position, length, rows int, key string) paging.Position {
	pos.Cursor = paging.Moved(pos.Cursor, length, rows, key)
	pos.Offset = paging.Scrolled(pos.Offset, pos.Cursor, rows, length)

	return pos
}

// addAll returns the act that appends items to the queue.
//
// Parameters:
//   - ctrl: the controller.
//
// Returns:
//   - actFunc: the act, which reports the controller's refusal.
func addAll(ctrl Controls) actFunc {
	return func(ctx context.Context, items []playback.Item) error {
		err := ctrl.Add(ctx, items)
		if err != nil {
			return fmt.Errorf("add: %w", err)
		}

		return nil
	}
}

// playAll returns the act that replaces the queue with items and plays the first.
//
// Parameters:
//   - ctrl: the controller.
//
// Returns:
//   - actFunc: the act, which reports the controller's refusal.
func playAll(ctrl Controls) actFunc {
	return func(ctx context.Context, items []playback.Item) error {
		err := ctrl.Play(ctx, items, 0)
		if err != nil {
			return fmt.Errorf("play: %w", err)
		}

		return nil
	}
}
