// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package equalizer

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/audio/eq"
	"github.com/nicholas-fedor/gofi/internal/playback/equalizer"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// equalizerDialog is the Equalizer dialog. It shows the preset the curve is, the On and Off choice,
// and a slider for the preamp and for each band, then Cancel and Done.
//
// Each change is stored at once, and the equalizer turns on with a change of the curve. Cancel
// stores the setting the dialog opened on again.
//
// An equalizerDialog holds no lock, so only the update loop may use it, and its writes run outside
// the loop.
type equalizerDialog struct {
	// writes stores the setting.
	writes *writer
	// run turns work into a command that runs outside the update loop.
	run ask.Run
	// kept is the setting the dialog opened on, which Cancel stores again.
	kept equalizer.Setting
	// set is the setting as the dialog shows it.
	set equalizer.Setting
	// focus is the control in focus.
	focus form.Focus
	// slider is the slider in focus among the sliders. It is 0 for the preamp, and the band's place
	// after it for a band.
	slider int
}

// Controls of the Equalizer dialog, in focus order. The zones of the stepper's arrows, the pills,
// and the sliders' cells count from controls up.
const (
	// presetControl is the stepper of the preset.
	presetControl = iota
	// switchControl is the On and Off choice.
	switchControl
	// slidersControl is the band sliders, which have the focus as the dialog opens.
	slidersControl
	// cancelControl is the Cancel button.
	cancelControl
	// doneControl is the Done button.
	doneControl
	// controls is how many controls take focus.
	controls
)

// Zones of the Equalizer dialog past its controls.
const (
	// earlierZone is the stepper's arrow to the preset before.
	earlierZone = controls + iota
	// laterZone is the stepper's arrow to the preset after.
	laterZone
	// onZone is the On pill.
	onZone
	// offZone is the Off pill.
	offZone
	// cellZones is the first slider cell's zone, from whose top each slider's cells follow.
	cellZones
)

// Sliders of the Equalizer dialog, from its board.
const (
	// sliders is how many sliders the dialog shows, which are the preamp and each band.
	sliders = eq.Bands + 1
	// gainStep is how far one press of up or down moves a slider, in dB.
	gainStep = 1
)

// The Equalizer dialog is an open dialog that lists its blank rows and moves the slider in focus
// with the wheel.
var (
	_ dialog.Dialog   = (*equalizerDialog)(nil)
	_ box.GapLister   = (*equalizerDialog)(nil)
	_ dialog.Scroller = (*equalizerDialog)(nil)
)

// newDialog returns the Equalizer dialog on a setting, with the focus on the sliders.
//
// Parameters:
//   - writes: stores the setting.
//   - run: turns work into a command that runs outside the update loop.
//   - set: the setting the dialog opens on.
//
// Returns:
//   - *equalizerDialog: the dialog.
func newDialog(writes *writer, run ask.Run, set equalizer.Setting) *equalizerDialog {
	return &equalizerDialog{
		writes: writes, run: run, kept: set, set: set,
		focus: form.Focus{At: slidersControl, Count: controls}, slider: 0,
	}
}

// Land takes nothing in, since the outcome of a write goes to the dialog's spec.
//
// Returns:
//   - tea.Cmd: nil.
//   - bool: false, since the dialog does not close.
//   - bool: false, since no message is the dialog's.
//
//nolint:nonamedreturns // Same-type returns need names.
func (*equalizerDialog) Land(tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	return nil, false, false
}

// Paste does nothing, since the dialog has no field.
//
// Returns:
//   - tea.Cmd: nil.
func (*equalizerDialog) Paste(string) tea.Cmd {
	return nil
}

// Release drops nothing, since the dialog has no secret.
func (*equalizerDialog) Release() {}

// change shows a setting and stores it.
//
// Parameters:
//   - set: the setting.
//
// Returns:
//   - tea.Cmd: the write, or nil when the setting did not change.
func (d *equalizerDialog) change(set equalizer.Setting) tea.Cmd {
	if set == d.set {
		return nil
	}

	d.set = set

	return d.write(set)
}

// gain returns a slider's gain in dB.
//
// Parameters:
//   - at: the slider, or 0 for the preamp.
//
// Returns:
//   - float64: the gain.
func (d *equalizerDialog) gain(at int) float64 {
	if at == 0 {
		return d.set.Curve.Preamp
	}

	return d.set.Curve.Gains[at-1]
}

// setGain sets a slider's gain within the range a slider takes, turns the equalizer on, and stores
// the setting.
//
// Parameters:
//   - at: the slider, or 0 for the preamp.
//   - gain: the gain in dB.
//
// Returns:
//   - tea.Cmd: the write, or nil when the setting did not change.
func (d *equalizerDialog) setGain(at int, gain float64) tea.Cmd {
	gain = min(max(gain, -eq.MaxGain), eq.MaxGain)

	curve := d.set.Curve
	if at == 0 {
		curve.Preamp = gain
	} else {
		curve.Gains[at-1] = gain
	}

	return d.change(equalizer.Setting{Curve: curve, On: true})
}
