// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tags

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dhowden/tag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// gainTagged is the gain data of every fixture that has ReplayGain tags.
var gainTagged = audio.Gain{
	TrackGain: -7.10, TrackPeak: 0.988831, AlbumGain: -6.50, AlbumPeak: 0.999969,
	TrackGainKnown: true, TrackPeakKnown: true, AlbumGainKnown: true, AlbumPeakKnown: true,
}

// readFixtureGain reads the gain data of a fixture in the scan package's testdata/gain.
//
// Parameters:
//   - t: the test.
//   - name: the fixture's file name.
//
// Returns:
//   - audio.Gain: the ReplayGain data the scanner reads from the fixture's tags.
func readFixtureGain(t *testing.T, name string) audio.Gain {
	t.Helper()

	file, err := os.Open(filepath.Join("..", "scan", "testdata", "gain", name))
	require.NoError(t, err)

	t.Cleanup(func() { _ = file.Close() })

	meta, err := tag.ReadFrom(file)
	require.NoError(t, err)

	return Gain(meta)
}

// TestReadGainFixtures covers reading the loudness tags of each format from generated files:
//   - Vorbis comments in FLAC and Ogg files, in either case.
//   - ID3v2 TXXX frames in an MP3 file.
//   - iTunes freeform atoms in an M4A file.
//   - R128 gains in an Opus file.
//   - a file without any.
func TestReadGainFixtures(t *testing.T) {
	t.Parallel()

	r128 := audio.Gain{
		TrackGain: -1234.0/256 + 5, AlbumGain: -5, TrackGainKnown: true, AlbumGainKnown: true,
	}

	// tests lists each fixture and the gain data its tags hold.
	tests := []struct {
		name string
		want audio.Gain
	}{
		{name: "track.flac", want: gainTagged},
		{name: "track.mp3", want: gainTagged},
		{name: "track.ogg", want: gainTagged},
		{name: "track.m4a", want: gainTagged},
		{name: "track.opus", want: r128},
		{name: "plain.flac", want: audio.Gain{}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, test.want, readFixtureGain(t, test.name))
		})
	}
}

// fakeMeta is tag metadata whose raw tags a test sets, for tag shapes no fixture holds.
type fakeMeta struct {
	tag.Metadata

	// raw is what Raw returns.
	raw map[string]any
}

// Raw returns the raw tags the test set.
//
// Returns:
//   - map[string]any: the tags, by name.
func (m fakeMeta) Raw() map[string]any { return m.raw }

// TestReadGainShapes covers tag shapes beyond the fixtures:
//   - R128 gains winning over ReplayGain tags.
//   - ID3v2.2 TXX frames.
//   - comment frames that are not loudness tags.
//   - MP4 values with their locale bytes.
//   - decimal commas.
//   - values that do not parse or lie out of range.
func TestReadGainShapes(t *testing.T) {
	t.Parallel()

	// tests lists raw tags and the gain data they give.
	tests := []struct {
		raw  map[string]any
		name string
		want audio.Gain
	}{
		{
			name: "r128 wins",
			raw:  map[string]any{"replaygain_track_gain": "-3 dB", "r128_track_gain": "0"},
			want: audio.Gain{TrackGain: 5, TrackGainKnown: true},
		},
		{
			name: "id3v2.2",
			raw:  map[string]any{"TXX": &tag.Comm{Description: "REPLAYGAIN_ALBUM_PEAK", Text: "0.5"}},
			want: audio.Gain{AlbumPeak: 0.5, AlbumPeakKnown: true},
		},
		{
			name: "comment frame",
			raw:  map[string]any{"COMM": &tag.Comm{Description: "replaygain_track_gain", Text: "-1 dB"}},
		},
		{
			name: "mp4 locale",
			raw:  map[string]any{"REPLAYGAIN_TRACK_GAIN": "\x00\x00\x00\x00+2.5 dB"},
			want: audio.Gain{TrackGain: 2.5, TrackGainKnown: true},
		},
		{
			name: "decimal comma",
			raw:  map[string]any{"replaygain_track_gain": "-7,25 dB", "replaygain_track_peak": "0,75"},
			want: audio.Gain{TrackGain: -7.25, TrackPeak: 0.75, TrackGainKnown: true, TrackPeakKnown: true},
		},
		{
			name: "broken",
			raw: map[string]any{
				"replaygain_track_gain": "loud", "replaygain_track_peak": "-1", "replaygain_album_gain": "nan dB",
				"replaygain_album_peak": "32767", "r128_track_gain": "99999", "title": 3,
			},
		},
		{
			name: "out of range",
			raw:  map[string]any{"replaygain_track_gain": "-80 dB", "r128_album_gain": "x"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, test.want, Gain(fakeMeta{Metadata: nil, raw: test.raw}))
		})
	}
}

// TestParseR128 covers converting R128 gains to ReplayGain gains relative to -18 LUFS. An R128
// gain counts 1/256 dB relative to -23 LUFS. The cases are at the ends of the signed 16-bit
// range and beyond it.
func TestParseR128(t *testing.T) {
	t.Parallel()

	// tests lists R128 texts and the ReplayGain gain each converts to.
	tests := []struct {
		text string
		want float64
		ok   bool
	}{
		{text: "0", want: 5, ok: true},
		{text: "-1280", want: 0, ok: true},
		{text: " 256 ", want: 6, ok: true},
		{text: "-32768", want: -123, ok: true},
		{text: "32767", want: 32767.0/256 + 5, ok: true},
		{text: "32768"},
		{text: "-1.5"},
		{text: ""},
	}

	for _, test := range tests {
		got, ok := parseR128(test.text)
		assert.Equal(t, test.ok, ok, test.text)
		assert.InDelta(t, test.want, got, 1e-12, test.text)
	}
}
