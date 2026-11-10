// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package replaygain

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// tagged is gain data with every value given: a track gain of -7 dB at a peak of 0.5, and an
// album gain of -5 dB at a peak of 0.8.
var tagged = audio.Gain{
	TrackGain: -7, TrackPeak: 0.5, AlbumGain: -5, AlbumPeak: 0.8,
	TrackGainKnown: true, TrackPeakKnown: true, AlbumGainKnown: true, AlbumPeakKnown: true,
}

// limitFor returns the largest gain in dB at which a peak stays at or under full scale.
//
// Parameters:
//   - peak: the peak.
//
// Returns:
//   - float64: the limit in dB.
func limitFor(peak float64) float64 {
	return -20 * math.Log10(peak)
}

// TestParseGainMode covers each mode's name reading back as the mode, and a name that is not a
// mode.
func TestParseGainMode(t *testing.T) {
	t.Parallel()

	for _, mode := range []Mode{ModeOff, ModeTrack, ModeAlbum, ModeAuto} {
		got, err := ParseMode(mode.String())
		require.NoError(t, err)
		assert.Equal(t, mode, got)
	}

	_, err := ParseMode("loud")
	require.ErrorIs(t, err, ErrUnknownMode)
	assert.Equal(t, "unknown", Mode(9).String())
}

// TestGainSourceString covers the name of each gain source, as the Now playing view shows it.
func TestGainSourceString(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "off", SourceNone.String())
	assert.Equal(t, "track", SourceTrack.String())
	assert.Equal(t, "album", SourceAlbum.String())
	assert.Equal(t, "fallback", SourceFallback.String())
	assert.Equal(t, "unknown", Source(9).String())
}

// TestMultiplier covers turning dB into the factor each sample is multiplied by, with 0 dB
// exactly 1, so a track without gain plays bit for bit.
func TestMultiplier(t *testing.T) {
	t.Parallel()

	assert.InDelta(t, 1, Applied{}.Multiplier(), 0)
	assert.InDelta(t, 0.5011872336272722, Applied{DB: -6}.Multiplier(), 1e-15)
	assert.InDelta(t, 2, Applied{DB: 20 * math.Log10(2)}.Multiplier(), 1e-12)
	assert.InDelta(t, 0.1, Applied{DB: -20}.Multiplier(), 1e-15)
}

// TestApplied covers working out a track's gain:
//   - off plays none.
//   - each mode plays its own gain and falls back to the other.
//   - a track with neither plays the fallback gain in place of gain and preamp.
//   - the preamp adds to a known gain.
//   - the clip limit lowers a gain to where the chosen peak, or else the other one, stays at
//     full scale.
//   - an unknown peak or the limit turned off lets the gain through.
func TestApplied(t *testing.T) {
	t.Parallel()

	trackOnly := audio.Gain{TrackGain: -3, TrackGainKnown: true}
	albumOnly := audio.Gain{AlbumGain: -4, AlbumPeak: 0.9, AlbumGainKnown: true, AlbumPeakKnown: true}
	trackPeakOnly := audio.Gain{AlbumGain: -2, TrackPeak: 0.5, AlbumGainKnown: true, TrackPeakKnown: true}

	// tests lists the settings, the gain data and the gain the track plays at.
	tests := []struct {
		// name names the case.
		name string
		// settings are the ReplayGain settings.
		settings Settings
		// gain is the track's gain data.
		gain audio.Gain
		// prefer is the gain the mode prefers for the track.
		prefer Mode
		// want is the applied gain.
		want Applied
	}{
		{name: "off", settings: Settings{Preamp: 6, Fallback: -3, Clip: true}, gain: tagged, prefer: ModeOff},
		{name: "track", gain: tagged, prefer: ModeTrack, want: Applied{DB: -7, Peak: 0.5, Source: SourceTrack}},
		{
			name: "unknown preference", gain: tagged, prefer: Mode(9),
			want: Applied{DB: -7, Peak: 0.5, Source: SourceTrack},
		},
		{name: "album", gain: tagged, prefer: ModeAlbum, want: Applied{DB: -5, Peak: 0.8, Source: SourceAlbum}},
		{
			name: "album falls back to track", gain: trackOnly, prefer: ModeAlbum,
			want: Applied{DB: -3, Source: SourceTrack},
		},
		{
			name: "track falls back to album", gain: albumOnly, prefer: ModeTrack,
			want: Applied{DB: -4, Peak: 0.9, Source: SourceAlbum},
		},
		{
			name: "fallback", settings: Settings{Preamp: 6, Fallback: -8}, gain: audio.Gain{}, prefer: ModeTrack,
			want: Applied{DB: -8, Source: SourceFallback},
		},
		{
			name: "preamp", settings: Settings{Preamp: 2.5}, gain: tagged, prefer: ModeTrack,
			want: Applied{DB: -4.5, Peak: 0.5, Source: SourceTrack},
		},
		{
			name: "clip limit", settings: Settings{Preamp: 14, Clip: true}, gain: tagged, prefer: ModeTrack,
			want: Applied{DB: limitFor(0.5), Peak: 0.5, Source: SourceTrack, Limited: true},
		},
		{
			name: "clip limit by album peak", settings: Settings{Preamp: 12, Clip: true}, gain: tagged,
			prefer: ModeAlbum, want: Applied{DB: limitFor(0.8), Peak: 0.8, Source: SourceAlbum, Limited: true},
		},
		{
			name: "clip limit by the other peak", settings: Settings{Preamp: 10, Clip: true}, gain: trackPeakOnly,
			prefer: ModeAlbum, want: Applied{DB: limitFor(0.5), Peak: 0.5, Source: SourceAlbum, Limited: true},
		},
		{
			name: "clip limit on the fallback", settings: Settings{Fallback: 9, Clip: true},
			gain: audio.Gain{TrackPeak: 0.5, TrackPeakKnown: true}, prefer: ModeTrack,
			want: Applied{DB: limitFor(0.5), Peak: 0.5, Source: SourceFallback, Limited: true},
		},
		{
			name: "under the clip limit", settings: Settings{Preamp: 3, Clip: true}, gain: tagged, prefer: ModeTrack,
			want: Applied{DB: -4, Peak: 0.5, Source: SourceTrack},
		},
		{
			name: "unknown peak", settings: Settings{Preamp: 12, Clip: true}, gain: trackOnly, prefer: ModeTrack,
			want: Applied{DB: 9, Source: SourceTrack},
		},
		{
			name: "clip limit off", settings: Settings{Preamp: 12}, gain: tagged, prefer: ModeTrack,
			want: Applied{DB: 5, Peak: 0.5, Source: SourceTrack},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := tt.settings.applied(&tt.gain, tt.prefer)
			assert.InDelta(t, tt.want.DB, got.DB, 1e-12)

			got.DB = tt.want.DB
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestAppliedClipHoldsPeak covers the clip limit on its own terms: with the limit on, the
// chosen peak times the multiplier never exceeds full scale, for any preamp.
func TestAppliedClipHoldsPeak(t *testing.T) {
	t.Parallel()

	settings := Settings{Mode: ModeTrack, Clip: true}

	for preamp := -15.0; preamp <= 15; preamp += 0.5 {
		settings.Preamp = preamp

		got := settings.applied(&tagged, ModeTrack)
		assert.LessOrEqual(t, got.Peak*got.Multiplier(), 1+1e-12, "preamp %v", preamp)
	}
}

// TestSanitized covers settings whose preamp or fallback is not finite counting as 0 dB, and
// the other settings kept.
func TestSanitized(t *testing.T) {
	t.Parallel()

	settings := Settings{Mode: ModeAuto, Preamp: math.NaN(), Fallback: math.Inf(-1), Clip: true}
	assert.Equal(t, Settings{Mode: ModeAuto, Clip: true}, settings.sanitized())

	settings = Settings{Mode: ModeTrack, Preamp: 2, Fallback: -6}
	assert.Equal(t, settings, settings.sanitized())
}
