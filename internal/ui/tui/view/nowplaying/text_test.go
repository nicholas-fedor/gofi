// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package nowplaying

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// TestTrackPlace covers where a track sits on its album:
//   - its number and its disc's count.
//   - the number alone while the count is not known.
//   - the disc first on an album of several discs.
//   - nothing while neither the disc nor the number is known.
func TestTrackPlace(t *testing.T) {
	t.Parallel()

	// tests lists each item with the place it reads.
	tests := []struct {
		name string
		want string
		item playback.Item
	}{
		{name: "number and count", item: playback.Item{Number: 6, TrackCount: 11}, want: "track 6 of 11"},
		{name: "number alone", item: playback.Item{Number: 6}, want: "track 6"},
		{name: "several discs", item: playback.Item{Disc: 2, Number: 3, TrackCount: 9}, want: "disc 2 · track 3 of 9"},
		{name: "first of several discs", item: playback.Item{Disc: 1, Number: 3, TrackCount: 9}, want: "disc 1 · track 3 of 9"},
		{name: "a disc without a number", item: playback.Item{Disc: 2, TrackCount: 9}, want: "disc 2"},
		{name: "a count without a number", item: playback.Item{TrackCount: 9}, want: ""},
		{name: "nothing known", item: playback.Item{}, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, trackPlace(&tt.item))
		})
	}
}

// TestGainText covers the ReplayGain row's texts:
//   - the board's album gain with its peak.
//   - each source's name.
//   - no peak while it is not known.
//   - the limited note of a gain the clip limit lowered.
func TestGainText(t *testing.T) {
	t.Parallel()

	// tests lists each gain with the value and the note it reads.
	tests := []struct {
		name  string
		value string
		note  string
		gain  playback.AppliedGain
	}{
		{
			name: "the board", value: "album  −7.1 dB  (peak 0.98)", note: "",
			gain: playback.AppliedGain{DB: -7.1, Peak: 0.98, Source: playback.GainFromAlbum, Limited: false},
		},
		{
			name: "a track gain", value: "track  +3.2 dB  (peak 0.71)", note: "",
			gain: playback.AppliedGain{DB: 3.2, Peak: 0.712, Source: playback.GainFromTrack, Limited: false},
		},
		{
			name: "a fallback gain", value: "fallback  −6.0 dB", note: "",
			gain: playback.AppliedGain{DB: -6, Peak: 0, Source: playback.GainFromFallback, Limited: false},
		},
		{
			name: "a limited gain", value: "track  −0.4 dB  (peak 1.05)", note: " · limited",
			gain: playback.AppliedGain{DB: -0.42, Peak: 1.05, Source: playback.GainFromTrack, Limited: true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			value, note := gainText(tt.gain)

			assert.Equal(t, tt.value, value)
			assert.Equal(t, tt.note, note)
		})
	}
}
