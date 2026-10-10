// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// tagged is gain data with every value given: a track gain of -7 dB at a peak of 0.5, and an
// album gain of -5 dB at a peak of 0.8.
var tagged = Gain{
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

// TestNewGain covers keeping the values a source gives and flagging them, and treating values
// that are not finite, gains beyond 50 dB, and peaks that are not positive or above 10 as not
// given.
func TestNewGain(t *testing.T) {
	t.Parallel()

	assert.Equal(t, tagged, NewGain(new(-7.0), new(0.5), new(-5.0), new(0.8)))
	assert.Equal(t, Gain{}, NewGain(nil, nil, nil, nil))
	assert.Equal(t, Gain{TrackGain: 0, TrackGainKnown: true}, NewGain(new(0.0), nil, nil, nil), "0 dB is a gain")
	assert.Equal(t, Gain{TrackGain: 50, TrackPeak: 10, TrackGainKnown: true, TrackPeakKnown: true},
		NewGain(new(50.0), new(10.0), nil, nil), "the bounds are included")

	for _, bad := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), 50.5, -51} {
		assert.Equal(t, Gain{}, NewGain(&bad, nil, &bad, nil), "gain %v", bad)
	}

	for _, bad := range []float64{math.NaN(), math.Inf(1), 0, -0.5, 10.5, 32767} {
		assert.Equal(t, Gain{}, NewGain(nil, &bad, nil, &bad), "peak %v", bad)
	}
}

// TestParseGainMode covers each mode's name reading back as the mode, and a name that is not a
// mode.
func TestParseGainMode(t *testing.T) {
	t.Parallel()

	for _, mode := range []GainMode{GainOff, GainTrack, GainAlbum, GainAuto} {
		got, err := ParseGainMode(mode.String())
		require.NoError(t, err)
		assert.Equal(t, mode, got)
	}

	_, err := ParseGainMode("loud")
	require.ErrorIs(t, err, ErrUnknownGainMode)
	assert.Equal(t, "unknown", GainMode(9).String())
}

// TestGainSourceString covers the name of each gain source, as the Now playing view shows it.
func TestGainSourceString(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "off", GainNone.String())
	assert.Equal(t, "track", GainFromTrack.String())
	assert.Equal(t, "album", GainFromAlbum.String())
	assert.Equal(t, "fallback", GainFromFallback.String())
	assert.Equal(t, "unknown", GainSource(9).String())
}

// TestMultiplier covers turning dB into the factor each sample is multiplied by, with 0 dB
// exactly 1, so a track without gain plays bit for bit.
func TestMultiplier(t *testing.T) {
	t.Parallel()

	assert.InDelta(t, 1, AppliedGain{}.Multiplier(), 0)
	assert.InDelta(t, 0.5011872336272722, AppliedGain{DB: -6}.Multiplier(), 1e-15)
	assert.InDelta(t, 2, AppliedGain{DB: 20 * math.Log10(2)}.Multiplier(), 1e-12)
	assert.InDelta(t, 0.1, AppliedGain{DB: -20}.Multiplier(), 1e-15)
}

// TestApplied covers working out a track's gain: off plays none, each mode plays its own gain
// and falls back to the other, a track with neither plays the fallback gain in place of gain and
// preamp, the preamp adds to a known gain, and the clip limit lowers a gain to where the chosen
// peak, or else the other one, stays at full scale, while an unknown peak or the limit turned
// off lets the gain through.
func TestApplied(t *testing.T) {
	t.Parallel()

	trackOnly := Gain{TrackGain: -3, TrackGainKnown: true}
	albumOnly := Gain{AlbumGain: -4, AlbumPeak: 0.9, AlbumGainKnown: true, AlbumPeakKnown: true}
	trackPeakOnly := Gain{AlbumGain: -2, TrackPeak: 0.5, AlbumGainKnown: true, TrackPeakKnown: true}

	// tests lists the settings, the gain data and the gain the track plays at.
	tests := []struct {
		// name names the case.
		name string
		// settings are the ReplayGain settings.
		settings GainSettings
		// gain is the track's gain data.
		gain Gain
		// prefer is the gain the mode prefers for the track.
		prefer GainMode
		// want is the applied gain.
		want AppliedGain
	}{
		{name: "off", settings: GainSettings{Preamp: 6, Fallback: -3, Clip: true}, gain: tagged, prefer: GainOff},
		{name: "track", gain: tagged, prefer: GainTrack, want: AppliedGain{DB: -7, Peak: 0.5, Source: GainFromTrack}},
		{
			name: "unknown preference", gain: tagged, prefer: GainMode(9),
			want: AppliedGain{DB: -7, Peak: 0.5, Source: GainFromTrack},
		},
		{name: "album", gain: tagged, prefer: GainAlbum, want: AppliedGain{DB: -5, Peak: 0.8, Source: GainFromAlbum}},
		{
			name: "album falls back to track", gain: trackOnly, prefer: GainAlbum,
			want: AppliedGain{DB: -3, Source: GainFromTrack},
		},
		{
			name: "track falls back to album", gain: albumOnly, prefer: GainTrack,
			want: AppliedGain{DB: -4, Peak: 0.9, Source: GainFromAlbum},
		},
		{
			name: "fallback", settings: GainSettings{Preamp: 6, Fallback: -8}, gain: Gain{}, prefer: GainTrack,
			want: AppliedGain{DB: -8, Source: GainFromFallback},
		},
		{
			name: "preamp", settings: GainSettings{Preamp: 2.5}, gain: tagged, prefer: GainTrack,
			want: AppliedGain{DB: -4.5, Peak: 0.5, Source: GainFromTrack},
		},
		{
			name: "clip limit", settings: GainSettings{Preamp: 14, Clip: true}, gain: tagged, prefer: GainTrack,
			want: AppliedGain{DB: limitFor(0.5), Peak: 0.5, Source: GainFromTrack, Limited: true},
		},
		{
			name: "clip limit by album peak", settings: GainSettings{Preamp: 12, Clip: true}, gain: tagged,
			prefer: GainAlbum, want: AppliedGain{DB: limitFor(0.8), Peak: 0.8, Source: GainFromAlbum, Limited: true},
		},
		{
			name: "clip limit by the other peak", settings: GainSettings{Preamp: 10, Clip: true}, gain: trackPeakOnly,
			prefer: GainAlbum, want: AppliedGain{DB: limitFor(0.5), Peak: 0.5, Source: GainFromAlbum, Limited: true},
		},
		{
			name: "clip limit on the fallback", settings: GainSettings{Fallback: 9, Clip: true},
			gain: Gain{TrackPeak: 0.5, TrackPeakKnown: true}, prefer: GainTrack,
			want: AppliedGain{DB: limitFor(0.5), Peak: 0.5, Source: GainFromFallback, Limited: true},
		},
		{
			name: "under the clip limit", settings: GainSettings{Preamp: 3, Clip: true}, gain: tagged, prefer: GainTrack,
			want: AppliedGain{DB: -4, Peak: 0.5, Source: GainFromTrack},
		},
		{
			name: "unknown peak", settings: GainSettings{Preamp: 12, Clip: true}, gain: trackOnly, prefer: GainTrack,
			want: AppliedGain{DB: 9, Source: GainFromTrack},
		},
		{
			name: "clip limit off", settings: GainSettings{Preamp: 12}, gain: tagged, prefer: GainTrack,
			want: AppliedGain{DB: 5, Peak: 0.5, Source: GainFromTrack},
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

	settings := GainSettings{Mode: GainTrack, Clip: true}

	for preamp := -15.0; preamp <= 15; preamp += 0.5 {
		settings.Preamp = preamp

		got := settings.applied(&tagged, GainTrack)
		assert.LessOrEqual(t, got.Peak*got.Multiplier(), 1+1e-12, "preamp %v", preamp)
	}
}

// TestSanitized covers settings whose preamp or fallback is not finite counting as 0 dB, and
// the other settings kept.
func TestSanitized(t *testing.T) {
	t.Parallel()

	settings := GainSettings{Mode: GainAuto, Preamp: math.NaN(), Fallback: math.Inf(-1), Clip: true}
	assert.Equal(t, GainSettings{Mode: GainAuto, Clip: true}, settings.sanitized())

	settings = GainSettings{Mode: GainTrack, Preamp: 2, Fallback: -6}
	assert.Equal(t, settings, settings.sanitized())
}
