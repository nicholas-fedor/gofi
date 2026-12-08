// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package replaygain

import (
	"errors"
	"fmt"
	"math"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// Mode is the ReplayGain mode: which gain plays, if any.
type Mode int

// Settings configure ReplayGain.
type Settings struct {
	// Mode is the ReplayGain mode.
	Mode Mode
	// Preamp is added to every gain a track has, in dB.
	Preamp float64
	// Fallback is the gain in dB of a track that has none. It replaces the gain and the preamp.
	Fallback float64
	// Clip reports whether the gain is limited so that the peak stays at or under full scale.
	Clip bool
}

// Source names the gain applied to a track.
type Source int

// Applied is the ReplayGain applied to a track.
type Applied struct {
	// DB is the gain applied in dB, with the preamp and the clip limit, or 0 when none is.
	DB float64
	// Peak is the peak sample level the clip limit used, or 0 when it is unknown.
	Peak float64
	// Source names the gain applied.
	Source Source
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
	source Source
	// gainKnown reports whether db was given.
	gainKnown bool
	// peakKnown reports whether peak was given.
	peakKnown bool
}

// ReplayGain modes. ModeOff is the zero value.
const (
	// ModeOff plays every track as it is.
	ModeOff Mode = iota
	// ModeTrack plays each track's own gain, which gives every track the same loudness.
	ModeTrack
	// ModeAlbum plays each album's gain, which preserves the album's dynamics.
	ModeAlbum
	// ModeAuto plays album gain while the queue plays tracks of one album in a row, and track
	// gain otherwise.
	ModeAuto
)

// Gain sources. SourceNone is the zero value.
const (
	// SourceNone means no gain applies, because ReplayGain is off or nothing plays.
	SourceNone Source = iota
	// SourceTrack means the track gain applies.
	SourceTrack
	// SourceAlbum means the album gain applies.
	SourceAlbum
	// SourceFallback means the fallback gain applies, because the track has no gain.
	SourceFallback
)

// Names and units.
const (
	// decibelsPerDecade converts between dB and an amplitude ratio.
	decibelsPerDecade = 20
	// unknownName is what a String method returns for a value that is none of its type's constants.
	unknownName = "unknown"
)

// errUnknownMode is returned for a ReplayGain setting whose value is not the name of a mode.
var errUnknownMode = errors.New("unknown ReplayGain mode")

// parseMode returns the mode a name names.
//
// Parameters:
//   - name: off, track, album or auto.
//
// Returns:
//   - Mode: the mode.
//   - error: a failure for any other name.
func parseMode(name string) (Mode, error) {
	for _, mode := range []Mode{ModeOff, ModeTrack, ModeAlbum, ModeAuto} {
		if mode.String() == name {
			return mode, nil
		}
	}

	return ModeOff, fmt.Errorf("%w: %q", errUnknownMode, name)
}

// Multiplier returns the factor the gain multiplies each sample by.
//
// Returns:
//   - float64: 10 to the power of DB/20, which is exactly 1 for 0 dB.
func (a Applied) Multiplier() float64 {
	if a.DB == 0 {
		return 1
	}

	return math.Pow(10, a.DB/decibelsPerDecade)
}

// String returns the mode's name, as the audio.replaygain setting spells it.
//
// Returns:
//   - string: off, track, album, auto, or unknown.
func (m Mode) String() string {
	switch m {
	case ModeOff:
		return "off"
	case ModeTrack:
		return "track"
	case ModeAlbum:
		return "album"
	case ModeAuto:
		return "auto"
	default:
		return unknownName
	}
}

// String names the source for display.
//
// Returns:
//   - string: off, track, album, fallback, or unknown.
func (s Source) String() string {
	switch s {
	case SourceNone:
		return "off"
	case SourceTrack:
		return "track"
	case SourceAlbum:
		return "album"
	case SourceFallback:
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
//   - prefer: [ModeTrack] or [ModeAlbum], or [ModeOff] for no gain.
//
// Returns:
//   - Applied: the gain, with no gain at all for [ModeOff].
func (s *Settings) applied(gain *audio.Gain, prefer Mode) Applied {
	if prefer == ModeOff {
		return Applied{DB: 0, Peak: 0, Source: SourceNone, Limited: false}
	}

	first, second := candidates(gain, prefer)
	if !first.gainKnown && second.gainKnown {
		first, second = second, first
	}

	out := Applied{DB: s.Fallback, Peak: 0, Source: SourceFallback, Limited: false}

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
//   - Applied: the gain, lowered and marked limited when the peak would clip.
func (s *Settings) limited(gain Applied) Applied {
	if !s.Clip || gain.Peak <= 0 {
		return gain
	}

	limit := -decibelsPerDecade * math.Log10(gain.Peak)
	if gain.DB > limit {
		gain.DB, gain.Limited = limit, true
	}

	return gain
}

// sanitized returns the settings with a preamp or fallback that is not finite set to 0 dB, so
// that no gain turns to NaN.
//
// Returns:
//   - Settings: the settings.
func (s *Settings) sanitized() Settings {
	out := *s

	if math.IsNaN(out.Preamp) || math.IsInf(out.Preamp, 0) {
		out.Preamp = 0
	}

	if math.IsNaN(out.Fallback) || math.IsInf(out.Fallback, 0) {
		out.Fallback = 0
	}

	return out
}

// candidates returns a track's two gains in the order a mode weighs them: the album gain first
// for [ModeAlbum], and the track gain first otherwise.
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
func candidates(gain *audio.Gain, prefer Mode) (first, second candidate) {
	track := candidate{
		db: gain.TrackGain, peak: gain.TrackPeak, source: SourceTrack,
		gainKnown: gain.TrackGainKnown, peakKnown: gain.TrackPeakKnown,
	}
	album := candidate{
		db: gain.AlbumGain, peak: gain.AlbumPeak, source: SourceAlbum,
		gainKnown: gain.AlbumGainKnown, peakKnown: gain.AlbumPeakKnown,
	}

	if prefer == ModeAlbum {
		return album, track
	}

	return track, album
}
