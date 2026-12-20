// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package eq

// Curve is the equalizer's setting: a gain for each band and a preamp, in dB.
type Curve struct {
	// Gains are the bands' gains in dB, lowest band first, each from -12 to 12.
	Gains [Bands]float64
	// Preamp is the gain of the whole sound in dB, from -12 to 12.
	Preamp float64
}

// Preset is a curve with a name, which the user can pick.
type Preset struct {
	// Name names the preset, such as Bass boost.
	Name string
	// Curve is the curve the preset sets.
	Curve Curve
}

// Bands is how many bands the equalizer has.
const Bands = 10

// MaxGain is the most a band or the preamp raises or lowers the sound, in dB.
const MaxGain = 12

// Frequencies returns the bands' center frequencies in Hz, an octave apart: the ISO octave bands
// from 31 Hz to 16 kHz.
//
// Returns:
//   - [Bands]float64: the frequencies, lowest first.
func Frequencies() [Bands]float64 {
	return [Bands]float64{31, 63, 125, 250, 500, 1000, 2000, 4000, 8000, 16000}
}

// Names returns the bands' names, lowest first: their frequencies in Hz below 1 kHz, and in kHz
// with a k from there, as in 63 and 2k.
//
// Returns:
//   - [Bands]string: the names.
func Names() [Bands]string {
	return [Bands]string{"31", "63", "125", "250", "500", "1k", "2k", "4k", "8k", "16k"}
}

// Presets returns the curves the user can pick from, Flat first.
//
// Returns:
//   - []Preset: the presets.
func Presets() []Preset {
	return []Preset{
		{Name: "Flat", Curve: Curve{Gains: [Bands]float64{}, Preamp: 0}},
		{Name: "Bass boost", Curve: Curve{Gains: [Bands]float64{6, 5, 4, 2, 0, 0, 0, 0, 0, 0}, Preamp: 0}},
		{Name: "Treble boost", Curve: Curve{Gains: [Bands]float64{0, 0, 0, 0, 0, 1, 2, 4, 5, 6}, Preamp: 0}},
		{Name: "Loudness", Curve: Curve{Gains: [Bands]float64{5, 4, 2, 0, -1, -1, 0, 2, 4, 5}, Preamp: 0}},
		{Name: "Vocal", Curve: Curve{Gains: [Bands]float64{-2, -2, -1, 1, 3, 4, 3, 1, 0, -1}, Preamp: 0}},
		{Name: "Bass cut", Curve: Curve{Gains: [Bands]float64{-8, -6, -4, -2, 0, 0, 0, 0, 0, 0}, Preamp: 0}},
	}
}

// Flat reports whether the curve leaves the sound as it is: every band and the preamp at 0 dB.
//
// Returns:
//   - bool: whether the curve is flat.
func (c *Curve) Flat() bool {
	return c.Preamp == 0 && c.Gains == [Bands]float64{}
}

// Named returns the name of the preset whose curve this is.
//
// Returns:
//   - string: the name.
//   - bool: false when no preset has the curve.
func (c *Curve) Named() (string, bool) {
	for _, preset := range Presets() {
		if preset.Curve == *c {
			return preset.Name, true
		}
	}

	return "", false
}
