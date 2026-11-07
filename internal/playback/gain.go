// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"errors"
	"fmt"
	"math"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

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

// candidate is one of a track's two gains, the track gain or the album gain, as they are weighed
// to work out the gain a track plays at.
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

// decibelsPerDecade converts between dB and an amplitude ratio.
const decibelsPerDecade = 20

// ErrUnknownGainMode is returned by [ParseGainMode] for a name that is not a mode.
var ErrUnknownGainMode = errors.New("unknown ReplayGain mode")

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
		return unknownName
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
		return unknownName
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
func (s *GainSettings) applied(gain *audio.Gain, prefer GainMode) AppliedGain {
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
func candidates(gain *audio.Gain, prefer GainMode) (first, second candidate) {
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
