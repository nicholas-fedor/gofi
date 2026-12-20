// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package eq

import "math"

// Filter applies a curve to stereo frames, as a bank of peaking filters, one for each band the
// curve raises or lowers. It keeps the filters' state from one call to the next. The sound then
// runs on without a seam between the chunks and the tracks it filters.
//
// A filter belongs to one goroutine, the audio thread's. It allocates nothing, takes no lock and
// computes its coefficients only when the curve or the rate changes.
type Filter struct {
	// curve is the curve the coefficients are for, or nil while the filter passes the sound on.
	curve *Curve
	// sections are the bands' peaking filters, lowest band first.
	sections [Bands]section
	// active lists the bands the curve changes, lowest first, in its first count places.
	active [Bands]int
	// rate is the sample rate the coefficients are for.
	rate int
	// count is how many bands the curve changes.
	count int
	// gain is the factor every sample is multiplied by before the bands.
	gain float64
}

// section is one band's peaking filter, a biquad in transposed direct form II, with its state for
// each channel.
type section struct {
	// state is each channel's two delayed values.
	state [2][2]float64
	// b0, b1 and b2 are the numerator's coefficients, and a1 and a2 the denominator's, divided by
	// the denominator's first.
	b0, b1, b2, a1, a2 float64
}

// Filter constants.
const (
	// doubleQ is twice the quality factor of a peaking filter one octave wide, the width of each
	// band, which the bandwidth term of the Audio EQ Cookbook's formulas divides by.
	doubleQ = 2 * math.Sqrt2
	// highestShare is the highest a band's frequency may be as a share of the sample rate. A band
	// above it, close to or past half the rate, is left out.
	highestShare = 0.45
	// tiny is the size below which a filter's state is set to 0, which keeps a filter that rings
	// out in silence from slowing down on subnormal numbers.
	tiny = 1e-25
)

// Apply filters frames in place through a curve at a sample rate. A nil or flat curve leaves the
// frames as they are. A band at 45% of the rate or above is left out, since a sample rate
// captures sound only up to half its value. The curve's largest boost of a band is taken off the
// whole sound. No band then raises the sound past the preamp, and a boost cannot clip what plays
// at full scale.
//
// Parameters:
//   - frames: the frames, changed in place.
//   - curve: the curve, or nil when the equalizer is off. The caller never changes a curve it
//     has handed over.
//   - rate: the frames' sample rate in Hz.
func (f *Filter) Apply(frames [][2]float64, curve *Curve, rate int) {
	if curve == nil || curve.Flat() {
		f.curve = nil

		return
	}

	if curve != f.curve || rate != f.rate {
		f.tune(curve, rate)
	}

	for i := range frames {
		frame := &frames[i]
		left, right := frame[0]*f.gain, frame[1]*f.gain

		for _, band := range f.active[:f.count] {
			sec := &f.sections[band]

			left = sec.step(0, left)
			right = sec.step(1, right)
		}

		frame[0], frame[1] = left, right
	}

	for _, band := range f.active[:f.count] {
		f.sections[band].flush()
	}
}

// tune computes the coefficients for a curve at a sample rate. A band that was in use keeps its
// state. A band that comes into use, or every band after the filter passed the sound on,
// starts from silence.
//
// Parameters:
//   - curve: the curve.
//   - rate: the sample rate in Hz.
func (f *Filter) tune(curve *Curve, rate int) {
	var was [Bands]bool

	if f.curve != nil {
		for _, band := range f.active[:f.count] {
			was[band] = true
		}
	}

	f.curve, f.rate, f.count = curve, rate, 0

	boost := 0.0

	for band, freq := range Frequencies() {
		gain := curve.Gains[band]
		if gain == 0 || freq >= highestShare*float64(rate) {
			continue
		}

		state := f.sections[band].state
		if !was[band] {
			state = [2][2]float64{}
		}

		f.sections[band] = peaking(freq, gain, float64(rate))
		f.sections[band].state = state
		f.active[f.count] = band
		f.count++

		boost = max(boost, gain)
	}

	f.gain = decibels(curve.Preamp - boost)
}

// flush sets the state values too small to hear to 0.
func (s *section) flush() {
	for ch := range s.state {
		for i, v := range s.state[ch] {
			if math.Abs(v) < tiny {
				s.state[ch][i] = 0
			}
		}
	}
}

// step filters one sample of a channel.
//
// Parameters:
//   - ch: the channel, 0 for left and 1 for right.
//   - in: the sample.
//
// Returns:
//   - float64: the filtered sample.
func (s *section) step(ch int, in float64) float64 {
	st := &s.state[ch]
	out := s.b0*in + st[0]

	st[0] = s.b1*in - s.a1*out + st[1]
	st[1] = s.b2*in - s.a2*out

	return out
}

// peaking returns a peaking filter one octave wide, from the Audio EQ Cookbook's formulas.
//
// Parameters:
//   - freq: the center frequency in Hz.
//   - gain: the gain at the center in dB.
//   - rate: the sample rate in Hz.
//
// Returns:
//   - section: the filter, with its state at silence.
func peaking(freq, gain, rate float64) section {
	amp := math.Pow(10, gain/40)
	w0 := 2 * math.Pi * freq / rate
	alpha := math.Sin(w0) / doubleQ
	cos := math.Cos(w0)
	a0 := 1 + alpha/amp

	return section{
		state: [2][2]float64{},
		b0:    (1 + alpha*amp) / a0,
		b1:    -2 * cos / a0,
		b2:    (1 - alpha*amp) / a0,
		a1:    -2 * cos / a0,
		a2:    (1 - alpha/amp) / a0,
	}
}

// decibels returns the factor a gain in dB multiplies a sample by.
//
// Parameters:
//   - gain: the gain in dB.
//
// Returns:
//   - float64: the factor.
func decibels(gain float64) float64 {
	return math.Pow(10, gain/20)
}
