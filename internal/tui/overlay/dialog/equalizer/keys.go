// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package equalizer

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/audio/eq"
	"github.com/nicholas-fedor/gofi/internal/playback/equalizer"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// resetKey sets the slider in focus to 0 dB.
const resetKey = "0"

// Key handles a key press.
//
// Esc and Cancel store the setting the dialog opened on again and close the dialog. Enter closes
// it, and keeps what it stored.
//
// Tab and shift+tab move the focus. Left and right pick the preset before or after, turn the
// equalizer on or off, or move between the sliders. Up and down move the slider in focus a dB, or
// the focus where it is on no slider, and 0 sets the slider to 0 dB.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the write the key starts, or nil.
//   - bool: whether the dialog closed.
func (d *equalizerDialog) Key(key, _ string) (tea.Cmd, bool) {
	switch {
	case key == keymap.Esc:
		return d.cancel(), true
	case key == keymap.Enter:
		return d.press()
	case d.focus.At == slidersControl && !tabs(key):
		return d.sliderKey(key), false
	case d.focus.Move(key):
		return nil, false
	default:
		return d.step(sideways(key)), false
	}
}

// Scroll moves the slider in focus a dB for a step of the wheel, wherever the focus is.
//
// Parameters:
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: the write the step starts, or nil.
func (d *equalizerDialog) Scroll(key string) tea.Cmd {
	return d.sliderKey(key)
}

// press acts on the control in focus for enter, which cancels on Cancel and on every other control
// closes the dialog with what it stored.
//
// Returns:
//   - tea.Cmd: the write, or nil.
//   - bool: true, since the dialog closes.
func (d *equalizerDialog) press() (tea.Cmd, bool) {
	if d.focus.At == cancelControl {
		return d.cancel(), true
	}

	return nil, true
}

// cancel stores the setting the dialog opened on again.
//
// Returns:
//   - tea.Cmd: the write, or nil when the setting did not change.
func (d *equalizerDialog) cancel() tea.Cmd {
	return d.change(d.kept)
}

// sliderKey handles a key on the sliders. left and right move between them, up and down move the
// one in focus a dB, and 0 sets it to 0 dB.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the write the key starts, or nil.
func (d *equalizerDialog) sliderKey(key string) tea.Cmd {
	switch key {
	case keymap.Left, keymap.ListLeft:
		d.slider = max(d.slider-1, 0)
	case keymap.Right, keymap.ListRight:
		d.slider = min(d.slider+1, sliders-1)
	case keymap.Up, keymap.ListUp:
		return d.setGain(d.slider, d.gain(d.slider)+gainStep)
	case keymap.Down, keymap.ListDown:
		return d.setGain(d.slider, d.gain(d.slider)-gainStep)
	case resetKey:
		return d.setGain(d.slider, 0)
	default:
	}

	return nil
}

// step moves the preset or the On and Off choice in focus a step.
//
// Parameters:
//   - by: -1 for the step left, 1 for the step right, or 0 for none.
//
// Returns:
//   - tea.Cmd: the write the step starts, or nil.
func (d *equalizerDialog) step(by int) tea.Cmd {
	switch {
	case by == 0:
		return nil
	case d.focus.At == presetControl:
		return d.pick(by)
	case d.focus.At == switchControl:
		return d.change(equalizer.Setting{Curve: d.set.Curve, On: by < 0})
	default:
		return nil
	}
}

// pick puts the preset before or after the curve in place of the curve, and turns the equalizer
// on. From a curve no preset has, the step after goes to the first preset and the step before to
// the last.
//
// Parameters:
//   - by: -1 for the preset before, or 1 for the preset after.
//
// Returns:
//   - tea.Cmd: the write, or nil when the setting did not change.
func (d *equalizerDialog) pick(by int) tea.Cmd {
	presets := eq.Presets()
	at := -1

	for i := range presets {
		if presets[i].Curve == d.set.Curve {
			at = i
		}
	}

	switch {
	case at < 0 && by > 0:
		at = 0
	case at < 0:
		at = len(presets) - 1
	default:
		at = (at + by + len(presets)) % len(presets)
	}

	return d.change(equalizer.Setting{Curve: presets[at].Curve, On: true})
}

// tabs reports whether a key is tab or shift+tab, which move the focus wherever it is.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - bool: whether the key is tab or shift+tab.
func tabs(key string) bool {
	return key == keymap.NextFocus || key == keymap.PrevFocus
}

// sideways returns the step a key takes left or right.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - int: -1 for left, 1 for right, or 0 for any other key.
func sideways(key string) int {
	switch key {
	case keymap.Left, keymap.ListLeft:
		return -1
	case keymap.Right, keymap.ListRight:
		return 1
	default:
		return 0
	}
}
