// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package equalizer

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/audio/eq"
)

// click clicks a place or a zone of the dialog, running the write it starts.
//
// Parameters:
//   - d: the dialog.
//   - at: the place or the zone.
//
// Returns:
//   - bool: whether the dialog closed.
func click(d *equalizerDialog, at int) bool {
	cmd, closed := d.Click(at)
	run(cmd)

	return closed
}

// TestClick covers the clicks: a control takes the focus, the stepper's arrows pick the preset
// before and after, the pills turn the equalizer on and off, a slider's cell sets it to the gain
// of its row, a slider's name puts the focus on it, and the buttons close the dialog, Cancel
// storing the setting it opened on. A zone past them does nothing.
func TestClick(t *testing.T) {
	t.Parallel()

	d, cfg := opened(t, flat)
	presets := eq.Presets()

	click(d, switchControl)
	assert.Equal(t, switchControl, d.focus.At)

	click(d, laterZone)
	assert.Equal(t, presetControl, d.focus.At)
	assert.Equal(t, presets[1].Curve, d.set.Curve)
	assert.True(t, d.set.On)

	click(d, earlierZone)
	assert.Equal(t, presets[0].Curve, d.set.Curve)

	click(d, offZone)
	assert.False(t, d.set.On)
	click(d, onZone)
	assert.True(t, d.set.On)

	click(d, cellZones+3*sliderRows)
	assert.Equal(t, slidersControl, d.focus.At)
	assert.Equal(t, 3, d.slider)
	assert.InDelta(t, 12.0, d.set.Curve.Gains[2], 0, "the top cell of the 125 Hz slider")

	click(d, cellZones+sliderRows-1)
	assert.InDelta(t, -12.0, d.set.Curve.Preamp, 0, "the bottom cell of the preamp")
	assert.Equal(t, d.set, stored(t, cfg))

	click(d, cellZones+sliders*sliderRows+5)
	assert.Equal(t, 5, d.slider, "the name of the 500 Hz slider")

	kept := d.set
	assert.False(t, click(d, cellZones+sliders*sliderRows+sliders))
	assert.Equal(t, kept, d.set)

	assert.True(t, click(d, cancelControl))
	assert.Equal(t, flat, stored(t, cfg))

	d, _ = opened(t, flat)
	assert.True(t, click(d, doneControl))
}
