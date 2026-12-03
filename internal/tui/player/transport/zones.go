// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package transport

import (
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// ControlZone is a control of a player, or the Queue view's repeat button, which does what its
// playback key does.
type ControlZone struct {
	// Key is the playback key the control stands for: space, n, p, s or r.
	Key string
}

// VolumeZone is the volume of a player, which the wheel turns up and down and a click mutes.
type VolumeZone struct{}

// EndZone is the time at the end of a player's progress, which a click turns between the length
// and the time left.
type EndZone struct{}

// controlPad is how far a control's zone reaches past its glyphs on either side, so a click next
// to a narrow glyph still hits it.
const controlPad = 1

// markTransport marks the controls tr places, each with a cell either side. Shuffle and repeat
// are marked across their boxes where tr has them. The play/pause button is marked across its
// box when it has one.
//
// Parameters:
//   - cv: the canvas to mark.
//   - tr: where the controls go.
//   - repeat: the repeat glyph, whose width the plain repeat control takes.
func markTransport(cv *canvas.Canvas, tr Transport, repeat string) {
	markModes(cv, tr, repeat)
	padded(cv, tr, tr.prevCol(), skipWidth, ControlZone{Key: "p"})
	padded(cv, tr, tr.nextCol(), skipWidth, ControlZone{Key: "n"})

	if tr.Boxed {
		width := tr.ButtonEnd() - tr.ButtonStart()
		cv.Mark(tr.ButtonStart(), tr.Row-1, width, layout.BlockRows, ControlZone{Key: keymap.Space})

		return
	}

	cv.Mark(tr.ButtonStart(), tr.Row, tr.ButtonEnd()-tr.ButtonStart(), 1, ControlZone{Key: keymap.Space})
}
