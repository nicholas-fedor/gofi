// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"maps"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/player"
)

// FailedStreams returns the stream addresses of the stations that would not play since gofi
// started and have not played since, which Browse marks.
//
// Returns:
//   - map[string]bool: true for each such station's stream address.
func (s *State) FailedStreams() map[string]bool {
	return maps.Clone(s.failed)
}

// noteFailures marks the stations a snapshot's error names as failing to play, and unmarks the
// current station once it is heard without redialing. A station that fails while it plays is
// marked again, since its error names it.
//
// Parameters:
//   - st: the snapshot.
func (s *State) noteFailures(st *playback.State) {
	if item, ok := player.Station(st); ok && st.Heard() && !st.Reconnecting {
		delete(s.failed, item.Ref)
	}

	streams, _ := stations.Failed(st)

	for _, stream := range streams {
		s.failed[stream] = true
	}
}
