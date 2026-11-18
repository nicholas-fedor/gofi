// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// trackAction is what a key does with the track under the cursor, such as playing it in place of
// the queue.
type trackAction func(ctx context.Context, ctrl view.Player, items []queue.Item) error

// add appends the track under the cursor to the queue, unless its source found it cannot play.
// On an album or a playlist, it adds the album's tracks or the playlist's videos.
//
// Returns:
//   - tea.Cmd: the command, or nil when the cursor is on none of them.
func (s *State) add() tea.Cmd {
	if track, ok := s.list.FocusedTrack(); ok {
		return s.withTrack(&track, addItems)
	}

	if album, ok := s.list.FocusedAlbum(); ok {
		return s.withAlbum(&album, addItems)
	}

	if playlist, ok := s.list.FocusedPlaylist(); ok {
		return s.withPlaylist(&playlist, addItems)
	}

	return nil
}

// allSources scopes a search of one source back to every source in search.
//
// Returns:
//   - tea.Cmd: the command that starts the search, or nil when every source is in scope already.
func (s *State) allSources() tea.Cmd {
	if s.list.Scope() == "" {
		return nil
	}

	return s.setScope("")
}

// enter plays the track under the cursor, unless its source found it cannot play. On an album or
// a playlist, it plays its tracks. On an artist, it asks the caller to open the artist's albums.
//
// Returns:
//   - tea.Cmd: the command, or nil when the cursor is on no result.
func (s *State) enter() tea.Cmd {
	if track, ok := s.list.FocusedTrack(); ok {
		return s.withTrack(&track, playItems)
	}

	if album, ok := s.list.FocusedAlbum(); ok {
		return s.withAlbum(&album, playItems)
	}

	if playlist, ok := s.list.FocusedPlaylist(); ok {
		return s.withPlaylist(&playlist, playItems)
	}

	if artist, ok := s.list.FocusedArtist(); ok {
		return ask.Ask(view.OpenArtistMsg{Artist: artist})
	}

	return nil
}

// scopeKey handles the keys of the results that change the scope. [ and ] cycle it. Right scopes
// the search to the source of the group under the cursor. Left scopes it to every source in
// search.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command that starts the search in its new scope, or nil when the scope stays.
func (s *State) scopeKey(key string) tea.Cmd {
	switch key {
	case keymap.PrevSource:
		return s.cycleScope(-1)
	case keymap.NextSource:
		return s.cycleScope(1)
	case keymap.SeeAll:
		return s.seeAll()
	case keymap.AllSources:
		return s.allSources()
	default:
		return nil
	}
}

// seeAll scopes a search of every source to the source of the group under the cursor, which
// asks it for up to 50 matches of each kind.
//
// Returns:
//   - tea.Cmd: the command that starts the search, or nil when one source is in scope already or
//     the cursor is on no result.
func (s *State) seeAll() tea.Cmd {
	row, ok := s.list.Selected()
	if s.list.Scope() != "" || !ok {
		return nil
	}

	return s.setScope(row.Key)
}

// withAlbum loads the tracks of an album a source found and hands them to fn, outside the update
// loop. An album of a source no longer listed loads nothing.
//
// Parameters:
//   - album: the album.
//   - fn: what to do with its tracks, such as play them.
//
// Returns:
//   - tea.Cmd: the load, or nil.
func (s *State) withAlbum(album *catalog.Album, fn trackAction) tea.Cmd {
	conn, ok := s.deps.Lineup.Connection(album.Source)
	if !ok || conn.Browser == nil {
		return nil
	}

	_, gen := s.deps.Lineup.Generation()
	browser, ref, ctrl := conn.Browser, album.Ref, s.rt.Player

	return s.rt.Load(conn.Key, gen, func(ctx context.Context) ([]queue.Item, error) {
		return source.AlbumItems(ctx, browser, ref)
	}, func(ctx context.Context, items []queue.Item) error { return fn(ctx, ctrl, items) })
}

// withPlaylist loads the tracks of a playlist a source found and hands them to fn, outside the
// update loop. A playlist of a source no longer listed, or that lists no playlists, loads nothing.
//
// Parameters:
//   - playlist: the playlist.
//   - fn: what to do with its tracks, such as play them.
//
// Returns:
//   - tea.Cmd: the load, or nil.
func (s *State) withPlaylist(playlist *catalog.Playlist, fn trackAction) tea.Cmd {
	conn, ok := s.deps.Lineup.Connection(playlist.Source)
	if !ok || conn.Lists == nil {
		return nil
	}

	_, gen := s.deps.Lineup.Generation()
	lister, warm, ctrl := conn.Lists, conn.Warm, s.rt.Player
	origin := catalog.Origin{Source: conn.Key, Ref: playlist.Ref}

	return s.deps.LoadPlaylist(conn.Key, gen, func(ctx context.Context) ([]queue.Item, error) {
		return library.PlaylistItems(ctx, lister, warm, nil, origin)
	}, func(ctx context.Context, items []queue.Item) error { return fn(ctx, ctrl, items) })
}

// withTrack hands a track to fn as a queue item through the controller, outside the update loop.
// A track its source found cannot play is not handed on.
//
// Parameters:
//   - track: the track.
//   - fn: what to do with the track.
//
// Returns:
//   - tea.Cmd: the command, which reports fn's failure, or nil for a track that does not play in
//     full.
func (s *State) withTrack(track *catalog.Track, fn trackAction) tea.Cmd {
	if s.gone(track) {
		return nil
	}

	items, ctrl := []queue.Item{queue.ItemOf(*track)}, s.rt.Player

	return s.rt.Call(func(ctx context.Context) error { return fn(ctx, ctrl, items) })
}

// playItems replaces the queue with items and plays the first.
//
// Parameters:
//   - ctx: bounds the controller call.
//   - ctrl: the controller.
//   - items: the items to play.
//
// Returns:
//   - error: the controller's refusal.
func playItems(ctx context.Context, ctrl view.Player, items []queue.Item) error {
	err := ctrl.Play(ctx, items, 0)
	if err != nil {
		return fmt.Errorf("play: %w", err)
	}

	return nil
}

// addItems appends items to the queue.
//
// Parameters:
//   - ctx: bounds the controller call.
//   - ctrl: the controller.
//   - items: the items to add.
//
// Returns:
//   - error: the controller's refusal.
func addItems(ctx context.Context, ctrl view.Player, items []queue.Item) error {
	err := ctrl.Add(ctx, items)
	if err != nil {
		return fmt.Errorf("add: %w", err)
	}

	return nil
}
