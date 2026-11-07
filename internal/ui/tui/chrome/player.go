// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package chrome

import (
	"github.com/nicholas-fedor/gofi/internal/ui/tui/player"
)

// TransportZone is a control of a player, or the Queue view's repeat button, which does what its
// playback key does.
type TransportZone struct {
	// Key is the playback key the control stands for: space, n, p, s or r.
	Key string
}

// VolumeZone is the volume of a player, which the wheel turns up and down and a click mutes.
type VolumeZone struct{}

// SeekZone is the progress bar of a player, which a click or a drag seeks along. It shows only
// for a track with a length.
type SeekZone struct{}

// NowViewZone is the cover art and the track's info block, which open the Now playing view.
type NowViewZone struct{}

// QueueViewZone is the next track at the right of a player, which opens the Queue view.
type QueueViewZone struct{}

// PlayerZones returns the zones the players mark their parts with.
//
// Returns:
//   - *player.Zones: the zones.
func PlayerZones() *player.Zones {
	return &player.Zones{
		Control:     func(key string) any { return TransportZone{Key: key} },
		Volume:      VolumeZone{},
		Seek:        SeekZone{},
		NowView:     NowViewZone{},
		QueueView:   QueueViewZone{},
		UpNextRow:   func(index int) any { return UpNextRowZone{Index: index} },
		UpNextEntry: func(id uint64, rows int) any { return UpNextPanelZone{ID: id, Rows: rows} },
	}
}
