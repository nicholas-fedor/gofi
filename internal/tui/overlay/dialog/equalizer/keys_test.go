// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package equalizer

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/eq"
	"github.com/nicholas-fedor/gofi/internal/playback/equalizer"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// press hands keys to the dialog, running each write, and reports whether the last one closed it.
//
// Parameters:
//   - d: the dialog.
//   - keys: the keys.
//
// Returns:
//   - bool: whether the dialog closed.
func press(d *equalizerDialog, keys ...string) bool {
	closed := false

	for _, key := range keys {
		cmd, done := d.Key(key, "")
		run(cmd)

		closed = done
	}

	return closed
}

// TestSliderKeys covers the keys on the sliders: left and right move between them, within the
// preamp and the last band, up and down move the one in focus a dB, and 0 sets it to 0 dB. A move
// turns the equalizer on. The wheel moves it as up and down do.
func TestSliderKeys(t *testing.T) {
	t.Parallel()

	d, cfg := opened(t, flat)

	press(d, keymap.Left)
	assert.Equal(t, 0, d.slider, "the preamp is the first slider")

	press(d, keymap.Right, keymap.Right, keymap.Up, keymap.Up, keymap.ListUp)
	assert.Equal(t, 2, d.slider)
	assert.InDelta(t, 3.0, d.set.Curve.Gains[1], 0, "the 63 Hz band")
	assert.True(t, d.set.On)

	run(d.Scroll(keymap.Down))
	assert.InDelta(t, 2.0, d.set.Curve.Gains[1], 0, "the wheel moves the slider in focus")

	press(d, resetKey)
	assert.InDelta(t, 0.0, d.set.Curve.Gains[1], 0)

	press(d, keymap.Down, keymap.ListDown)
	assert.InDelta(t, -2.0, d.set.Curve.Gains[1], 0)
	assert.Equal(t, d.set, stored(t, cfg))

	press(d, keymap.ListRight, keymap.Right, keymap.Right, keymap.Right, keymap.Right, keymap.Right, keymap.Right,
		keymap.Right, keymap.Right, keymap.Right, keymap.ListLeft)
	assert.Equal(t, sliders-2, d.slider, "the last band is the last slider")
}

// TestControlKeys covers the keys on the other controls: tab and shift+tab move the focus, as up
// and down do away from the sliders. On the preset, left and right pick the preset before and
// after, from a curve no preset has to the first or the last, and turn the equalizer on. On the
// choice, left turns it on and right off. Other keys do nothing.
func TestControlKeys(t *testing.T) {
	t.Parallel()

	d, cfg := opened(t, flat)
	presets := eq.Presets()

	press(d, keymap.PrevFocus, keymap.PrevFocus)
	require.Equal(t, presetControl, d.focus.At)

	press(d, keymap.Right)
	assert.Equal(t, equalizer.Setting{Curve: presets[1].Curve, On: true}, d.set)

	press(d, keymap.Left, keymap.ListLeft)
	assert.Equal(t, presets[len(presets)-1].Curve, d.set.Curve, "the step before Flat goes to the last")

	d.set.Curve.Gains[4] = 7

	press(d, keymap.Right)
	assert.Equal(t, presets[0].Curve, d.set.Curve, "from Custom the step after goes to the first")

	d.set.Curve.Gains[4] = 7

	press(d, keymap.Left)
	assert.Equal(t, presets[len(presets)-1].Curve, d.set.Curve, "from Custom the step before goes to the last")

	press(d, keymap.Down)
	require.Equal(t, switchControl, d.focus.At)

	press(d, keymap.Right)
	assert.False(t, d.set.On)
	press(d, keymap.ListLeft)
	assert.True(t, d.set.On)
	assert.Equal(t, d.set, stored(t, cfg))

	press(d, keymap.NextFocus, keymap.NextFocus)
	assert.Equal(t, cancelControl, d.focus.At, "tab leaves the sliders")

	press(d, keymap.Up)
	assert.Equal(t, slidersControl, d.focus.At, "up moves the focus back to the sliders")

	kept := d.set

	press(d, keymap.PrevFocus, keymap.PrevFocus, "x")
	assert.Equal(t, presetControl, d.focus.At)
	assert.Equal(t, kept, d.set, "other keys do nothing")
}

// TestClosingKeys covers closing the dialog: esc and Cancel store the setting it opened on again,
// and enter on any other control closes it with what it stored.
func TestClosingKeys(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name string
		keys []string
		want equalizer.Setting
	}{
		{name: "esc", keys: []string{keymap.Up, keymap.Esc}, want: flat},
		{
			name: "cancel", keys: []string{keymap.Up, keymap.NextFocus, keymap.Enter}, want: flat,
		},
		{
			name: "done", keys: []string{keymap.Up, keymap.Enter},
			want: equalizer.Setting{Curve: eq.Curve{Gains: [eq.Bands]float64{}, Preamp: 1}, On: true},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			d, cfg := opened(t, flat)

			assert.True(t, press(d, tt.keys...))
			assert.Equal(t, tt.want, stored(t, cfg))
		})
	}
}
