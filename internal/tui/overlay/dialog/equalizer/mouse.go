// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package equalizer

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback/equalizer"
)

// Click acts on a place in the focus order or a zone past it.
//
// A control takes the focus, and a button is pressed. An arrow of the stepper picks the preset
// before or after, and a pill turns the equalizer on or off. A slider's cell sets the slider to the
// gain of the cell's row, and a slider's name puts the focus on it.
//
// Parameters:
//   - at: the place or the zone.
//
// Returns:
//   - tea.Cmd: the write the click starts, or nil.
//   - bool: whether the dialog closed.
func (d *equalizerDialog) Click(at int) (tea.Cmd, bool) {
	switch {
	case at == cancelControl || at == doneControl:
		d.focus.At = at

		return d.press()
	case at >= 0 && at < controls:
		d.focus.At = at

		return nil, false
	default:
		return d.clickZone(at), false
	}
}

// clickZone acts on a click past the controls, on an arrow of the stepper, a pill, a slider's cell,
// or a slider's name.
//
// Parameters:
//   - at: the zone.
//
// Returns:
//   - tea.Cmd: the write the click starts, or nil.
func (d *equalizerDialog) clickZone(at int) tea.Cmd {
	names := cellZones + sliders*sliderRows

	switch {
	case at == earlierZone:
		d.focus.At = presetControl

		return d.pick(-1)
	case at == laterZone:
		d.focus.At = presetControl

		return d.pick(1)
	case at == onZone || at == offZone:
		d.focus.At = switchControl

		return d.change(equalizer.Setting{Curve: d.set.Curve, On: at == onZone})
	case at >= cellZones && at < names:
		d.focus.At, d.slider = slidersControl, (at-cellZones)/sliderRows

		return d.setGain(d.slider, float64(zeroRow-topRow-(at-cellZones)%sliderRows)*rowGain)
	case at >= names && at < names+sliders:
		d.focus.At, d.slider = slidersControl, at-names

		return nil
	default:
		return nil
	}
}
