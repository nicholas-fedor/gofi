// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package chrome

import (
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/player"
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

// compactShift moves the compact player's controls this far left of the center column, so the
// controls and the volume after them balance against the Next block.
const compactShift = 3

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

// drawCompactPlayer draws the compact layout's player at the bottom of the window: the divider and
// the player rows, with the next track mirrored on the right. A radio station with no entry after
// it shows its description on the right of the last info row, above the stream's format on the
// live row. The info block opens the Now playing view, and the next track opens the Queue view.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - playing: what the player shows.
//   - pal: the styles to draw with.
func drawCompactPlayer(cv *canvas.Canvas, playing *Playing, pal *style.Palette) {
	zones := PlayerZones()
	width, row := cv.Width(), cv.Height()-layout.CompactPlayerRows
	surface := style.On(pal.Theme, theme.Surface)
	st := playing.State

	cv.Fill(0, row, width, layout.CompactPlayerRows, surface.Base)
	player.DrawDivider(cv, row, &surface)

	area, tr := player.InsetBlock(width, row+1, width/layout.Halves-compactShift)
	free := player.DrawBlock(cv, &area, tr, st, playing.Mark, playing.Icons, zones, &surface)

	player.MarkInfoBlock(cv, area.Col, area.Row, tr, zones)

	next, ok := st.Next()
	if !ok {
		end := area.Col + area.Width

		player.DrawLiveDescription(cv, free[layout.BlockRows-1], end, row+layout.BlockRows, st, &surface)

		return
	}

	player.DrawNextLabel(cv, row, zones, &surface)

	lines := caption.TrackLines(&next, &surface)
	player.DrawNextBlock(cv, free, area.Col+area.Width, row+1, lines[:], zones)
}
