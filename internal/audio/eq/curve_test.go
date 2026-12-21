// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package eq

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestFrequencies covers the ten bands being an octave apart within the ISO rounding, from 31 Hz to
// 16 kHz.
func TestFrequencies(t *testing.T) {
	t.Parallel()

	freqs := Frequencies()
	assert.InDelta(t, 31.0, freqs[0], 0)
	assert.InDelta(t, 16000.0, freqs[Bands-1], 0)

	for band := 1; band < Bands; band++ {
		assert.InDelta(t, 2.0, freqs[band]/freqs[band-1], 0.05, "band %d is an octave above the one below", band)
	}
}

// TestPresets covers the presets. Flat comes first, every name appears once, and every gain is
// within the range a band takes.
func TestPresets(t *testing.T) {
	t.Parallel()

	presets := Presets()
	assert.Equal(t, "Flat", presets[0].Name)
	assert.True(t, presets[0].Curve.Flat())

	names := map[string]bool{}

	for _, preset := range presets {
		assert.False(t, names[preset.Name], "%s shows once", preset.Name)
		names[preset.Name] = true

		for _, gain := range preset.Curve.Gains {
			assert.LessOrEqual(t, gain, float64(MaxGain), preset.Name)
			assert.GreaterOrEqual(t, gain, float64(-MaxGain), preset.Name)
		}
	}
}

// TestCurveFlatAndNamed covers telling a flat curve and naming the curve of a preset. A curve no preset
// has is not named.
func TestCurveFlatAndNamed(t *testing.T) {
	t.Parallel()

	flat := Curve{Gains: [Bands]float64{}, Preamp: 0}
	assert.True(t, flat.Flat())

	name, ok := flat.Named()
	assert.True(t, ok)
	assert.Equal(t, "Flat", name)

	bass := Presets()[1].Curve
	assert.False(t, bass.Flat())

	name, ok = bass.Named()
	assert.True(t, ok)
	assert.Equal(t, "Bass boost", name)

	custom := Curve{Gains: [Bands]float64{1}, Preamp: 0}
	_, ok = custom.Named()
	assert.False(t, ok)

	louder := Curve{Gains: [Bands]float64{}, Preamp: 3}
	assert.False(t, louder.Flat(), "a preamp changes the sound")
}
