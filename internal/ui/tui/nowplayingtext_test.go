// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/sources/radio"
)

// TestTrackPlace covers where a track sits on its album: its number and its disc's count, the
// number alone while the count is not known, the disc first on an album of several discs, and
// nothing while neither the disc nor the number is known.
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

// TestNowViewSource covers the source line: a server the sidebar lists with its host, a source
// listed without a host, such as the local files, and a source the sidebar does not list, which
// shows its kind, as a radio station does.
func TestNowViewSource(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		boardServerKey: "Navidrome · music.home.lan",
		local.Name:     "Local",
		"jellyfin:1":   "Jellyfin",
		radio.Name:     "Internet radio",
		"plex:9":       "Plex",
	}

	for key, want := range tests {
		t.Run(key, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, want, nowViewSource(designMenu(), key))
		})
	}
}

// TestOutputText covers the output line: the backend, the rate and the format, the backend left
// out when the output cannot tell it, and nothing for the zero device.
func TestOutputText(t *testing.T) {
	t.Parallel()

	// tests lists each device with the line it reads.
	tests := []struct {
		name   string
		want   string
		device audio.Device
	}{
		{name: "the board", device: nowViewOutput, want: "ALSA default · 44.1 kHz · float32"},
		{
			name:   "no backend",
			device: audio.Device{Backend: "", Format: "float32", SampleRate: 48000},
			want:   "48 kHz · float32",
		},
		{
			name:   "the null output",
			device: audio.Device{Backend: "null", Format: "float32", SampleRate: 44100},
			want:   "null · 44.1 kHz · float32",
		},
		{name: "the zero device", device: audio.Device{Backend: "", Format: "", SampleRate: 0}, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, outputText(tt.device))
		})
	}
}
