// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// PlaysStream reports whether a queue item plays a station from its stream address, as [Item]
// queues one. The zero item plays no station.
//
// Parameters:
//   - item: the item, such as the current one.
//   - rawURL: the station's stream address.
//
// Returns:
//   - bool: whether the item streams the address.
func PlaysStream(item *playback.Item, rawURL string) bool {
	return item.Ref != "" && item.Ref == rawURL
}

// PlaysNamed reports whether a queue item plays the station with a name, as a favorite or a play
// names a station, by the ID the item does not carry: the item is a radio item titled by the
// station's name, as [Item] titles it.
//
// Parameters:
//   - item: the item, such as the current one.
//   - name: the station's name.
//
// Returns:
//   - bool: whether the item plays the station.
func PlaysNamed(item *playback.Item, name string) bool {
	return item.Source == source.RadioKey && item.Title == name
}

// Failed returns the stations a playback snapshot's error names as failing to open or play.
//
// Parameters:
//   - st: the snapshot.
//
// Returns:
//   - []string: the stations' stream addresses, in the error's order.
//   - bool: whether the error names an entry, and every entry it names is a station still in the
//     queue.
func Failed(st *playback.State) ([]string, bool) {
	ids := playback.Failed(st.Err)
	streams := make([]string, 0, len(ids))

	for _, id := range ids {
		at := slices.IndexFunc(st.Queue, func(entry playback.Entry) bool { return entry.ID == id })
		if at >= 0 && st.Queue[at].Item.Source == source.RadioKey {
			streams = append(streams, st.Queue[at].Item.Ref)
		}
	}

	return streams, len(ids) > 0 && len(streams) == len(ids)
}
