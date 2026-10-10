// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"
)

// openDetail opens the album detail of the album under the cursor and asks its source for the
// album's tracks, under the source's current generation, so a source switch cancels the request.
// While the Albums tab lists playlists, it opens the playlist's detail, which lists its videos.
//
// Returns:
//   - tea.Cmd: the command that loads the tracks, or nil when there is no source or the cursor is
//     on no loaded album.
func (m *Model) openDetail() tea.Cmd {
	src, ok := m.lineup.active()
	if !ok {
		return nil
	}

	album, ok := m.view.albums.row(m.view.albumList.cursor)
	if !ok {
		return nil
	}

	m.view.detail = newAlbumDetail(&album, m.ctrl, m.call)
	m.view.detail.playlist = m.view.playlists
	m.view.detail.resize(panelHeight(m.height))

	return m.loadDetail(&src)
}

// loadDetail asks src for the tracks of the open album detail, under the current generation, or
// for the videos of the open playlist.
//
// Parameters:
//   - src: the source the album comes from.
//
// Returns:
//   - tea.Cmd: the command, which delivers an albumTracksMsg.
func (m *Model) loadDetail(src *Source) tea.Cmd {
	ctx, gen := m.lineup.generation()
	loader := src.Browser.AlbumTracks

	if lister, ok := playlistsOf(src); ok && m.view.detail.playlist {
		loader = lister.PlaylistTracks
	}

	return m.view.detail.load(ctx, gen, loader)
}

// detailKey handles a key press while the album detail shows. The detail takes its own keys, and
// every other key of the Albums tab waits for the detail to close. The source keys reach
// sourceKey first, so [ and ] switch the source, which closes the detail.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
func (m *Model) detailKey(key string) tea.Cmd {
	cmd, _ := m.view.detail.key(key)

	return cmd
}

// landDetail takes in the tracks the album detail asked for. An answer for the open album and
// its generation sets the source's status, as a page of albums does, and its failure is logged.
// Other answers are stale and dropped.
//
// Parameters:
//   - msg: the tracks, or why they could not be loaded.
func (m *Model) landDetail(msg *albumTracksMsg) {
	if m.view.detail == nil || !m.view.detail.land(msg) {
		return
	}

	m.lineup.report(msg.gen, msg.key, msg.err)

	if msg.err != nil {
		m.log.Warn().Err(msg.err).Str("source", msg.key).Msg("could not load album")
	}
}

// reloadDetail asks the active source again for the tracks of the open album detail, as a
// refresh of the source does, or does nothing while no detail shows.
//
// Returns:
//   - tea.Cmd: the command that loads the tracks, or nil.
func (m *Model) reloadDetail() tea.Cmd {
	src, ok := m.lineup.active()
	if m.view.detail == nil || !ok {
		return nil
	}

	return m.loadDetail(&src)
}
