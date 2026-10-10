// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"errors"
	"fmt"
	"math"
)

// Gain is a track's ReplayGain data, as its tags or its server give it: the gain in dB that
// brings the track, or its whole album, to the ReplayGain reference loudness of -18 LUFS, and the
// peak sample level of each. Each value has a flag that reports whether the source gave it, and
// a value the source does not give is 0.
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

// GainMode is the ReplayGain mode: which gain plays, if any.
type GainMode int

// GainSettings configure ReplayGain.
type GainSettings struct {
	// Mode is the ReplayGain mode.
	Mode GainMode
	// Preamp is added to every gain a track has, in dB.
	Preamp float64
	// Fallback is the gain in dB of a track that has none. It replaces the gain and the preamp.
	Fallback float64
	// Clip reports whether the gain is limited so that the peak stays at or under full scale.
	Clip bool
}

// GainSource names the gain applied to a track.
type GainSource int

// AppliedGain is the ReplayGain applied to a track.
type AppliedGain struct {
	// DB is the gain applied in dB, with the preamp and the clip limit, or 0 when none is.
	DB float64
	// Peak is the peak sample level the clip limit used, or 0 when it is unknown.
	Peak float64
	// Source names the gain applied.
	Source GainSource
	// Limited reports whether the clip limit lowered the gain.
	Limited bool
}

// candidate is one of a track's two gains, as [GainSettings.applied] weighs them.
type candidate struct {
	// db is the gain in dB.
	db float64
	// peak is the peak level that goes with the gain.
	peak float64
	// source names the gain.
	source GainSource
	// gainKnown reports whether db was given.
	gainKnown bool
	// peakKnown reports whether peak was given.
	peakKnown bool
}

// ReplayGain modes. GainOff is the zero value.
const (
	// GainOff plays every track as it is.
	GainOff GainMode = iota
	// GainTrack plays each track's own gain, so every track plays at the same loudness.
	GainTrack
	// GainAlbum plays each album's gain, so an album keeps its own dynamics.
	GainAlbum
	// GainAuto plays album gain while the queue plays tracks of one album in a row, and track
	// gain otherwise.
	GainAuto
)

// Gain sources. GainNone is the zero value.
const (
	// GainNone means no gain applies, because ReplayGain is off or nothing plays.
	GainNone GainSource = iota
	// GainFromTrack means the track gain applies.
	GainFromTrack
	// GainFromAlbum means the album gain applies.
	GainFromAlbum
	// GainFromFallback means the track has no gain, so the fallback gain applies.
	GainFromFallback
)

// Bounds of the values a source may give. Anything beyond them is a broken tag.
const (
	// maxGainDB is the largest gain in either direction, in dB.
	maxGainDB = 50
	// maxPeak is the largest peak level. Peaks written on an integer sample scale, such as
	// 32767, lie far beyond it.
	maxPeak = 10
	// decibelsPerDecade converts between dB and an amplitude ratio.
	decibelsPerDecade = 20
)

// ErrUnknownGainMode is returned by [ParseGainMode] for a name that is not a mode.
var ErrUnknownGainMode = errors.New("unknown ReplayGain mode")

// NewGain returns the Gain of the values a source gives. A gain that is not finite or lies
// beyond 50 dB either way, and a peak that is not finite, not positive or above 10, counts as
// not given, so a Gain never holds NaN.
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

// ParseGainMode returns the mode a name names.
//
// Parameters:
//   - name: off, track, album or auto.
//
// Returns:
//   - GainMode: the mode.
//   - error: [ErrUnknownGainMode] for any other name.
func ParseGainMode(name string) (GainMode, error) {
	for _, mode := range []GainMode{GainOff, GainTrack, GainAlbum, GainAuto} {
		if mode.String() == name {
			return mode, nil
		}
	}

	return GainOff, fmt.Errorf("%w: %q", ErrUnknownGainMode, name)
}

// Multiplier returns the factor the gain multiplies each sample by.
//
// Returns:
//   - float64: 10 to the power of DB/20, which is exactly 1 for 0 dB.
func (a AppliedGain) Multiplier() float64 {
	if a.DB == 0 {
		return 1
	}

	return math.Pow(10, a.DB/decibelsPerDecade)
}

// String returns the mode's name, as the audio.replaygain setting spells it.
//
// Returns:
//   - string: off, track, album, auto, or unknown.
func (m GainMode) String() string {
	switch m {
	case GainOff:
		return "off"
	case GainTrack:
		return "track"
	case GainAlbum:
		return "album"
	case GainAuto:
		return "auto"
	default:
		return "unknown"
	}
}

// String names the source for display.
//
// Returns:
//   - string: off, track, album, fallback, or unknown.
func (s GainSource) String() string {
	switch s {
	case GainNone:
		return "off"
	case GainFromTrack:
		return "track"
	case GainFromAlbum:
		return "album"
	case GainFromFallback:
		return "fallback"
	default:
		return "unknown"
	}
}

// applied works out the gain a track plays at. The preferred gain plays when the track has it,
// and otherwise the other one. A track with neither plays at the fallback gain. The clip limit
// then lowers the gain until the peak of the chosen gain, or else the other peak, stays at or
// under full scale.
//
// Parameters:
//   - gain: the track's gain data.
//   - prefer: [GainTrack] or [GainAlbum], or [GainOff] for no gain.
//
// Returns:
//   - AppliedGain: the gain, with no gain at all for [GainOff].
func (s *GainSettings) applied(gain *Gain, prefer GainMode) AppliedGain {
	if prefer == GainOff {
		return AppliedGain{DB: 0, Peak: 0, Source: GainNone, Limited: false}
	}

	first, second := candidates(gain, prefer)
	if !first.gainKnown && second.gainKnown {
		first, second = second, first
	}

	out := AppliedGain{DB: s.Fallback, Peak: 0, Source: GainFromFallback, Limited: false}

	if first.gainKnown {
		out.DB, out.Source = first.db+s.Preamp, first.source
	}

	switch {
	case first.peakKnown:
		out.Peak = first.peak
	case second.peakKnown:
		out.Peak = second.peak
	default:
	}

	return s.limited(out)
}

// limited applies the clip limit, when it is on, to a gain whose peak is known: it lowers the
// gain to where the peak plays at full scale.
//
// Parameters:
//   - gain: the gain.
//
// Returns:
//   - AppliedGain: the gain, lowered and marked limited when the peak would clip.
func (s *GainSettings) limited(gain AppliedGain) AppliedGain {
	if !s.Clip || gain.Peak <= 0 {
		return gain
	}

	limit := -decibelsPerDecade * math.Log10(gain.Peak)
	if gain.DB > limit {
		gain.DB, gain.Limited = limit, true
	}

	return gain
}

// candidates returns a track's two gains in the order a mode weighs them: the album gain first
// for [GainAlbum], and the track gain first otherwise.
//
// Parameters:
//   - gain: the track's gain data.
//   - prefer: the preferred gain.
//
// Returns:
//   - first: the preferred gain.
//   - second: the other gain.
//
//nolint:nonamedreturns // Same-type returns need names.
func candidates(gain *Gain, prefer GainMode) (first, second candidate) {
	track := candidate{
		db: gain.TrackGain, peak: gain.TrackPeak, source: GainFromTrack,
		gainKnown: gain.TrackGainKnown, peakKnown: gain.TrackPeakKnown,
	}
	album := candidate{
		db: gain.AlbumGain, peak: gain.AlbumPeak, source: GainFromAlbum,
		gainKnown: gain.AlbumGainKnown, peakKnown: gain.AlbumPeakKnown,
	}

	if prefer == GainAlbum {
		return album, track
	}

	return track, album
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
