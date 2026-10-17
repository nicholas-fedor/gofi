// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// searchEnter plays the track under the cursor, unless its source found it cannot play, loads
// and plays the album or the playlist under it, or opens the albums of the artist under it.
//
// Returns:
//   - tea.Cmd: the command, or nil when the cursor is on no result.
func (m *Model) searchEnter() tea.Cmd {
	search := m.view.search

	if track, ok := search.selectedTrack(); ok {
		if isGone(search.gone, &track) {
			return nil
		}

		items, ctrl := []playback.Item{track.Item()}, m.ctrl

		return m.call(func(ctx context.Context) error { return playAll(ctx, ctrl, items) })
	}

	if album, ok := search.selectedAlbum(); ok {
		return m.foundAlbum(album.Source, album.Ref, playAll)
	}

	if playlist, ok := search.selectedPlaylist(); ok {
		return m.foundPlaylist(playlist.Source, playlist.Ref, playAll)
	}

	if artist, ok := search.selectedArtist(); ok {
		return m.openArtist(&artist)
	}

	return nil
}

// searchAdd appends the track under the cursor, unless its source found it cannot play, or the
// tracks of the album or the videos of the playlist under it, to the queue.
//
// Returns:
//   - tea.Cmd: the command, or nil when the cursor is on none of them.
func (m *Model) searchAdd() tea.Cmd {
	search := m.view.search

	if track, ok := search.selectedTrack(); ok {
		if isGone(search.gone, &track) {
			return nil
		}

		items, ctrl := []playback.Item{track.Item()}, m.ctrl

		return m.call(func(ctx context.Context) error { return addAll(ctx, ctrl, items) })
	}

	if album, ok := search.selectedAlbum(); ok {
		return m.foundAlbum(album.Source, album.Ref, addAll)
	}

	if playlist, ok := search.selectedPlaylist(); ok {
		return m.foundPlaylist(playlist.Source, playlist.Ref, addAll)
	}

	return nil
}

// foundAlbum loads the tracks of an album a search found from the album's own source, which
// need not be the active one, and hands them to fn.
//
// Parameters:
//   - key: the key of the album's source.
//   - ref: the Ref of the album.
//   - fn: what to do with the album's tracks.
//
// Returns:
//   - tea.Cmd: the command, which delivers a tracksMsg, or nil when no source has key.
func (m *Model) foundAlbum(key, ref string, fn albumAction) tea.Cmd {
	src, ok := m.lineup.byKey(key)
	if !ok {
		return nil
	}

	return m.loadAlbum(&src, ref, fn)
}

// scopeKey handles the keys of the results that change the scope: [ and ] cycle it, seeAllKey
// scopes the search to the source of the group under the cursor, and allSourcesKey scopes it to
// every source in search.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command that starts the search in its new scope, or nil when the scope stays.
func (m *Model) scopeKey(key string) tea.Cmd {
	switch key {
	case "[":
		return m.view.search.cycleScope(-1)
	case "]":
		return m.view.search.cycleScope(1)
	case seeAllKey:
		return m.seeAll()
	case allSourcesKey:
		return m.allSources()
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
func (m *Model) seeAll() tea.Cmd {
	search := m.view.search

	line, ok := search.selected()
	if search.scope != "" || !ok {
		return nil
	}

	return search.setScope(search.groups[line.group].source.Key)
}

// allSources scopes a search of one source back to every source in search.
//
// Returns:
//   - tea.Cmd: the command that starts the search, or nil when every source is in scope already.
func (m *Model) allSources() tea.Cmd {
	search := m.view.search
	if search.scope == "" {
		return nil
	}

	return search.setScope("")
}
