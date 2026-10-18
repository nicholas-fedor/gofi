// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albumdetail

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// tracksMsg delivers the tracks of the album the detail asked for, or why they could not be
// loaded.
type tracksMsg struct {
	// err is why the tracks could not be loaded, or nil.
	err error
	// key is the key of the album's source, for the source's status.
	key string
	// ref is the Ref of the album.
	ref string
	// tracks are the album's tracks.
	tracks []sources.Track
	// gen is the generation the tracks were asked for in.
	gen uint64
}

// BackMsg asks the caller to close the detail and show the list it opened from again.
type BackMsg struct{}

// Update handles the messages of the album detail: the tracks it asked for, which arrive whether
// it still shows or not. An answer for the open album and its generation sets the source's
// status, and its failure is logged. Other answers are stale and dropped.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: nil, since landing tracks starts nothing.
//   - bool: whether the message was the album detail's to handle, as the tracks of a detail that
//     has closed still are.
func (s *State) Update(msg tea.Msg) (tea.Cmd, bool) {
	landed, ok := msg.(tracksMsg)
	if !ok {
		return nil, false
	}

	if s == nil || !s.land(&landed) {
		return nil, true
	}

	s.deps.Lineup.Report(landed.gen, landed.key, landed.err)

	if landed.err != nil {
		s.deps.Log.Warn().Err(landed.err).Str("source", landed.key).Msg("could not load album")
	}

	return nil, true
}

// land stores the tracks of the open album. An answer for another album, or from an older
// generation, is dropped.
//
// Parameters:
//   - msg: the tracks, or why they could not be loaded.
//
// Returns:
//   - bool: whether the answer belonged to the open album and its generation.
func (s *State) land(msg *tracksMsg) bool {
	if msg.gen != s.list.Gen || msg.key != s.album.Source || msg.ref != s.album.Ref {
		return false
	}

	s.list.Land(msg.tracks, msg.err)

	return true
}
