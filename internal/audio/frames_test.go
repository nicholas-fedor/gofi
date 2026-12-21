// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// TestFrameTime covers turning frames into a time. A count past 9.2e9 frames still gives its time,
// which a station reaches after 53 hours at 48 kHz and 6.7 hours at 384 kHz. Only a time past the
// longest Duration fails to fit.
func TestFrameTime(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		frames int64
		rate   int
		want   time.Duration
		fits   bool
	}{
		{name: "one second", frames: 44100, rate: 44100, want: time.Second, fits: true},
		{name: "rounded down", frames: 1, rate: 3, want: 333_333_333, fits: true},
		{name: "none", frames: 0, rate: 48000, want: 0, fits: true},
		{name: "58 hours at 48 kHz", frames: 10_000_000_000, rate: 48000, want: 208_333_333_333_333, fits: true},
		{name: "7 hours at 384 kHz", frames: 10_000_000_000, rate: 384_000, want: 26_041_666_666_666, fits: true},
		{name: "a timescale of 1 GHz", frames: math.MaxInt64, rate: int(time.Second), want: math.MaxInt64, fits: true},
		{name: "past 292 years", frames: math.MaxInt64, rate: 48000, want: math.MaxInt64, fits: false},
		{name: "past 64 bits", frames: math.MaxInt64, rate: 1, want: math.MaxInt64, fits: false},
		{name: "negative count", frames: -1, rate: 48000, want: 0, fits: false},
		{name: "no rate", frames: 48000, rate: 0, want: 0, fits: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, fits := FrameTime(tt.frames, tt.rate)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.fits, fits)
		})
	}
}

// TestSecondsTime covers turning seconds with a fraction into a time. A count whose nanoseconds
// pass the longest Duration gives that Duration, and a negative count or NaN gives 0, none of which
// fits.
func TestSecondsTime(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		seconds float64
		want    time.Duration
		fits    bool
	}{
		{name: "a fraction", seconds: 1.5, want: 1500 * time.Millisecond, fits: true},
		{name: "none", seconds: 0, want: 0, fits: true},
		{name: "an hour", seconds: 3600, want: time.Hour, fits: true},
		{name: "just below the longest Duration", seconds: 9_223_372_036, want: 9_223_372_036 * time.Second, fits: true},
		{name: "past 292 years", seconds: 9_223_372_037, want: math.MaxInt64, fits: false},
		{name: "past 64 bits", seconds: 1e30, want: math.MaxInt64, fits: false},
		{name: "infinite", seconds: math.Inf(1), want: math.MaxInt64, fits: false},
		{name: "negative", seconds: -3, want: 0, fits: false},
		{name: "negative infinity", seconds: math.Inf(-1), want: 0, fits: false},
		{name: "NaN", seconds: math.NaN(), want: 0, fits: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, fits := SecondsTime(tt.seconds)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.fits, fits)
		})
	}
}

// TestFrameCount covers turning a time into frames. A span past 53 hours at 48 kHz still gives its
// frames, although its nanoseconds times the rate pass 64 bits.
func TestFrameCount(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		span time.Duration
		rate int
		want int
	}{
		{name: "one second", span: time.Second, rate: 44100, want: 44100},
		{name: "rounded down", span: 333, rate: 3_000_000, want: 0},
		{name: "60 hours at 48 kHz", span: 60 * time.Hour, rate: 48000, want: 10_368_000_000},
		{name: "7 hours at 384 kHz", span: 7 * time.Hour, rate: 384_000, want: 9_676_800_000},
		{name: "past the largest int", span: math.MaxInt64, rate: math.MaxInt, want: math.MaxInt},
		{name: "negative span", span: -time.Second, rate: 48000, want: 0},
		{name: "no rate", span: time.Second, rate: 0, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, FrameCount(tt.span, tt.rate))
		})
	}
}

// TestFramesAllocateNothing covers that the conversions allocate nothing, since the audio engine
// calls them while it streams. It runs alone, since AllocsPerRun counts every goroutine's
// allocations.
func TestFramesAllocateNothing(t *testing.T) {
	allocs := testing.AllocsPerRun(100, func() {
		_, _ = FrameTime(10_000_000_000, 384_000)
		_ = FrameCount(60*time.Hour, 48000)
		_, _ = SecondsTime(3723.5)
	})
	assert.Zero(t, allocs)
}
