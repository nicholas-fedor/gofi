// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

import "math"

// Gain is a track's ReplayGain data, as its tags or its server give it. It holds the gain in dB
// that brings the track or its whole album to the ReplayGain reference loudness of -18 LUFS. It
// also holds the peak sample level of each. Each value has a flag that reports whether the
// source gave it, and a value the source does not give is 0.
type Gain struct {
	// TrackGain is the track gain in dB.
	TrackGain float64
	// TrackPeak is the track's peak sample level, where 1 is full scale.
	TrackPeak float64
	// AlbumGain is the album gain in dB.
	AlbumGain float64
	// AlbumPeak is the album's peak sample level, where 1 is full scale.
	AlbumPeak float64
	// TrackGainKnown reports whether TrackGain was given.
	TrackGainKnown bool
	// TrackPeakKnown reports whether TrackPeak was given.
	TrackPeakKnown bool
	// AlbumGainKnown reports whether AlbumGain was given.
	AlbumGainKnown bool
	// AlbumPeakKnown reports whether AlbumPeak was given.
	AlbumPeakKnown bool
}

// Bounds of the values a source may give. Anything beyond them is a broken tag.
const (
	// maxGainDB is the largest gain in either direction, in dB.
	maxGainDB = 50
	// maxPeak is the largest peak level. Peaks written on an integer sample scale, such as
	// 32767, lie far beyond it.
	maxPeak = 10
)

// NewGain returns the Gain of the values a source gives. A gain that is not finite or lies
// beyond 50 dB either way counts as not given. A peak counts as not given when it is not finite,
// not positive or above 10. A Gain built this way never contains NaN.
//
// Parameters:
//   - trackGain: the track gain in dB, or nil when not given.
//   - trackPeak: the track peak, or nil when not given.
//   - albumGain: the album gain in dB, or nil when not given.
//   - albumPeak: the album peak, or nil when not given.
//
// Returns:
//   - Gain: the gain.
func NewGain(trackGain, trackPeak, albumGain, albumPeak *float64) Gain {
	var gain Gain

	gain.TrackGain, gain.TrackGainKnown = validGain(trackGain)
	gain.TrackPeak, gain.TrackPeakKnown = validPeak(trackPeak)
	gain.AlbumGain, gain.AlbumGainKnown = validGain(albumGain)
	gain.AlbumPeak, gain.AlbumPeakKnown = validPeak(albumPeak)

	return gain
}

// validGain returns a gain a source gave, when it is one.
//
// Parameters:
//   - db: the gain in dB, or nil.
//
// Returns:
//   - float64: the gain, or 0.
//   - bool: whether db is a finite gain within 50 dB either way.
func validGain(db *float64) (float64, bool) {
	if db == nil || math.IsNaN(*db) || math.Abs(*db) > maxGainDB {
		return 0, false
	}

	return *db, true
}

// validPeak returns a peak a source gave, when it is one.
//
// Parameters:
//   - peak: the peak level, or nil.
//
// Returns:
//   - float64: the peak, or 0.
//   - bool: whether peak is above 0 and at most 10.
func validPeak(peak *float64) (float64, bool) {
	if peak == nil || !(*peak > 0) || *peak > maxPeak {
		return 0, false
	}

	return *peak, true
}
