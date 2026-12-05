// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artists

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// loader loads the tracks of what a key acts on, such as an album, as queue items.
type loader func(ctx context.Context, browser source.Browser) ([]queue.Item, error)

// actFunc hands the items a key loaded to the controller, such as to play them.
type actFunc func(ctx context.Context, items []queue.Item) error

// act handles enter, a and A in the column in focus:
//   - enter on an artist moves into its albums.
//   - enter on an album plays it.
//   - enter on a track plays its album from that track.
//   - A adds the artist's albums one at a time, the album, or the album of the track.
//   - a adds the same, except that on a track it adds just the track.
//
// Parameters:
//   - key: keymap.Enter, keymap.Add, keymap.AddAlbum or keymap.AddAlbumShift.
//
// Returns:
//   - tea.Cmd: the command, or nil when the cursor is on nothing loaded.
func (s *State) act(key string) tea.Cmd {
	switch s.focus {
	case paneArtists:
		if key == keymap.Enter {
			s.forward()

			return nil
		}

		artist, ok := s.artists.Focused()
		if !ok {
			return nil
		}

		return s.add.StartAdd(&artist, s.artists.Key(), s.browser, s.albumOrder())
	case paneAlbums:
		if key == keymap.Enter {
			return s.withAlbum(playAll(s.rt.Player))
		}

		return s.withAlbum(enqueued(s.rt.Player, view.AddToQueue))
	case paneTracks:
		return s.trackAction(key)
	default:
		return nil
	}
}

// forward moves the focus one column right, when the column there holds a row to land on.
func (s *State) forward() {
	switch s.focus {
	case paneArtists:
		if length, _ := s.albums.Length(); length > 0 {
			s.focus = paneAlbums
		}
	case paneAlbums:
		if len(s.tracks) > 0 {
			s.focus = paneTracks
		}
	default:
		// The Tracks column is the last.
	}
}

// Key handles a key press of the Artists view:
//   - the movement keys move the cursor of the column in focus.
//   - left and right move the focus between the columns, and esc moves it back.
//   - enter opens an artist or plays an album or a track.
//   - a and A add to the queue.
//
// The arrows always switch columns here, so they never seek. [ and ] ask the TUI to make the
// source before or after the active one active, and ctrl+s opens the source menu.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the key is the view's. Other keys are left to the TUI, such as the tab keys
//     or the playback keys. So is esc in the Artists column. While the source menu shows, it
//     takes every key but the quit keys.
func (s *State) Key(key, _ string) (tea.Cmd, bool) {
	if s.pickers.Menu() {
		return s.pickers.Key(key)
	}

	if cmd, ok := s.pickers.Key(key); ok {
		return cmd, true
	}

	switch key {
	case keymap.Left:
		s.focus = max(s.focus-1, paneArtists)

		return nil, true
	case keymap.Right:
		s.forward()

		return nil, true
	case keymap.Esc:
		if s.focus == paneArtists {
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

// load runs fn outside the update loop through the caller's load, as the Albums tab does. The
// load reports how loading and the controller call went, so the outcome sets the source's status.
//
// Parameters:
//   - fn: loads the items.
//   - act: what to do with the items.
//
// Returns:
//   - tea.Cmd: the command.
func (s *State) load(fn loader, act actFunc) tea.Cmd {
	browser := s.browser

	return s.rt.Load(s.artists.Key(), s.artists.Gen(), func(ctx context.Context) ([]queue.Item, error) {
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
	case paneArtists:
		s.artists.Move(key)

		return tea.Batch(s.loadArtists(), s.pickArtist())
	case paneAlbums:
		s.albums.Move(key)

		return tea.Batch(s.loadAlbums(), s.pickAlbum())
	case paneTracks:
		s.trackList = moved(s.trackList, len(s.tracks), s.rows, key)

		return nil
	default:
		return nil
	}
}

// trackAction handles enter, a and A in the Tracks column:
//   - enter replaces the queue with the album and plays it from the track under the cursor.
//   - a adds the track.
//   - A adds the album.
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

	items, ctrl, start := queue.Of(s.tracks), s.rt.Player, s.trackList.Cursor

	switch key {
	case keymap.Enter:
		return s.rt.Call(func(ctx context.Context) error {
			err := ctrl.Play(ctx, items, start)
			if err != nil {
				return fmt.Errorf("play: %w", err)
			}

			return nil
		})
	case keymap.Add:
		return s.enqueueTrack(view.AddToQueue)
	default:
		return s.rt.Call(func(ctx context.Context) error { return view.AddToQueue(ctx, ctrl, items) })
	}
}

// playNext has what the cursor of the column in focus is on play right after what plays, as the
// Play next entry of a context menu does: the album under the album cursor, or the track under
// the track cursor.
//
// Returns:
//   - tea.Cmd: the command, or nil when the cursor is on nothing loaded or on an artist.
func (s *State) playNext() tea.Cmd {
	switch s.focus {
	case paneAlbums:
		return s.withAlbum(enqueued(s.rt.Player, view.PlayNext))
	case paneTracks:
		return s.enqueueTrack(view.PlayNext)
	default:
		return nil
	}
}

// enqueueTrack hands the track under the track cursor to the queue, as a and Play next do.
//
// Parameters:
//   - act: how the track joins the queue.
//
// Returns:
//   - tea.Cmd: the player's call, or nil when no track has loaded.
func (s *State) enqueueTrack(act view.Enqueue) tea.Cmd {
	if s.trackList.Cursor >= len(s.tracks) {
		return nil
	}

	items, ctrl, at := queue.Of(s.tracks), s.rt.Player, s.trackList.Cursor

	return s.rt.Call(func(ctx context.Context) error { return act(ctx, ctrl, items[at:at+1]) })
}

// withAlbum loads the tracks of the album under the album cursor and hands them to act.
//
// Parameters:
//   - act: what to do with the tracks.
//
// Returns:
//   - tea.Cmd: the command, or nil when the cursor is on no loaded album.
func (s *State) withAlbum(act actFunc) tea.Cmd {
	album, ok := s.albums.Focused()
	if !ok || album.Ref == "" {
		return nil
	}

	return s.load(func(ctx context.Context, browser source.Browser) ([]queue.Item, error) {
		tracks, err := browser.AlbumTracks(ctx, album.Ref)
		if err != nil {
			return nil, fmt.Errorf("load album: %w", err)
		}

		return queue.Of(tracks), nil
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

// enqueued returns the act that hands items to the queue.
//
// Parameters:
//   - ctrl: the controller.
//   - act: how the items join the queue.
//
// Returns:
//   - actFunc: the act, which reports the controller's refusal.
func enqueued(ctrl view.Player, act view.Enqueue) actFunc {
	return func(ctx context.Context, items []queue.Item) error { return act(ctx, ctrl, items) }
}

// playAll returns the act that replaces the queue with items and plays the first.
//
// Parameters:
//   - ctrl: the controller.
//
// Returns:
//   - actFunc: the act, which reports the controller's refusal.
func playAll(ctrl view.Player) actFunc {
	return func(ctx context.Context, items []queue.Item) error {
		err := ctrl.Play(ctx, items, 0)
		if err != nil {
			return fmt.Errorf("play: %w", err)
		}

		return nil
	}
}
