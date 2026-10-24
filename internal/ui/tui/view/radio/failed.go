// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"maps"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/player"
)

// FailedStations returns the stations a playback snapshot's error names as failing to open or
// play.
//
// Parameters:
//   - st: the snapshot.
//
// Returns:
//   - []string: the stations' stream addresses, in the error's order.
//   - bool: whether the error names an entry, and every entry it names is a station still in the
//     queue.
func FailedStations(st *playback.State) ([]string, bool) {
	ids := playback.Failed(st.Err)
	streams := make([]string, 0, len(ids))

	for _, id := range ids {
		at := slices.IndexFunc(st.Queue, func(entry playback.Entry) bool { return entry.ID == id })
		if at >= 0 && st.Queue[at].Item.Source == sources.RadioKey {
			streams = append(streams, st.Queue[at].Item.Ref)
		}
	}

	return streams, len(ids) > 0 && len(streams) == len(ids)
}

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

	streams, _ := FailedStations(st)

	for _, stream := range streams {
		s.failed[stream] = true
	}
}
