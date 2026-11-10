// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// IsStation reports whether a queue item is a radio station's stream, as [Item] queues one. Such
// an item has no length and is marked by its station.
//
// Parameters:
//   - item: the item.
//
// Returns:
//   - bool: whether the item comes from internet radio.
func IsStation(item *queue.Item) bool {
	return item.Source == source.RadioKey
}

// PlaysStream reports whether a queue item plays a station from its stream address, as [Item]
// queues one. The zero item plays no station.
//
// Parameters:
//   - item: the item, such as the current one.
//   - rawURL: the station's stream address.
//
// Returns:
//   - bool: whether the item streams the address.
func PlaysStream(item *queue.Item, rawURL string) bool {
	return item.Ref != "" && item.Ref == rawURL
}

// PlaysNamed reports whether a queue item plays the station with a name. A favorite or a play
// names a station this way, by the ID the item does not carry. The item plays it when it is a
// radio item titled by the station's name, as [Item] titles it.
//
// Parameters:
//   - item: the item, such as the current one.
//   - name: the station's name.
//
// Returns:
//   - bool: whether the item plays the station.
func PlaysNamed(item *queue.Item, name string) bool {
	return IsStation(item) && item.Title == name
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
	ids := queue.Failed(st.Err)
	streams := make([]string, 0, len(ids))

	for _, id := range ids {
		at := slices.IndexFunc(st.Queue, func(entry queue.Entry) bool { return entry.ID == id })
		if at >= 0 && st.Queue[at].Item.Source == source.RadioKey {
			streams = append(streams, st.Queue[at].Item.Ref)
		}
	}

	return streams, len(ids) > 0 && len(streams) == len(ids)
}

// Current returns the current entry's item, as the queue holds it, when it plays a radio station.
// The item has the station's name in its title rather than what its stream says is on air.
//
// Parameters:
//   - st: the playback state.
//
// Returns:
//   - queue.Item: the station's item, or the zero item.
//   - bool: whether a radio station is current.
func Current(st *playback.State) (queue.Item, bool) {
	item, ok := st.CurrentItem()
	if !ok || !IsStation(&item) {
		return queue.Item{}, false
	}

	return item, true
}
