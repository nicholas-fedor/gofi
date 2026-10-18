// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
)

// tracksMsg reports how loading an album's tracks for play or add went, and how the controller
// call that followed went.
type tracksMsg struct {
	// loadErr is why the tracks could not be loaded, or nil.
	loadErr error
	// playErr is why the controller refused the tracks, or nil. It says nothing about the source.
	playErr error
	// key is the key of the source the tracks were asked of.
	key string
	// gen is the generation of the source set the key was pressed in.
	gen uint64
	// playlist reports whether the tracks were a playlist's, which a failure to load them names.
	playlist bool
}

// landTracks takes in the outcome of loading an album's tracks for play or add. The load sets
// the source's status, as a page of albums does, and either failure is logged and shows as a
// toast.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: nil, since an error toast has no timer.
func (m *Model) landTracks(msg *tracksMsg) tea.Cmd {
	m.lineup.report(msg.gen, msg.key, msg.loadErr)

	switch {
	case msg.loadErr != nil && msg.playlist:
		m.log.Warn().Err(msg.loadErr).Str("source", msg.key).Msg("could not load playlist")

		return m.view.toasts.Fail(msg.loadErr, toast.PlaylistTitle)
	case msg.loadErr != nil:
		m.log.Warn().Err(msg.loadErr).Str("source", msg.key).Msg("could not load album")

		return m.view.toasts.Fail(msg.loadErr, toast.AlbumTitle)
	case msg.playErr != nil:
		m.log.Warn().Err(msg.playErr).Msg("playback command failed")

		return m.view.toasts.Fail(msg.playErr, toast.PlayTitle)
	default:
		// The album plays or joins the queue.
		return nil
	}
}
