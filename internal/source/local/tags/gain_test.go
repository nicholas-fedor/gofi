// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tags

import (
	"os"
	"path/filepath"
	"testing"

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

	found, err := Read(t.Context(), file)
	require.NoError(t, err)

	return found.Gain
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

// TestGain covers loudness fields beyond the fixtures:
//   - R128 gains winning over ReplayGain ones.
//   - decimal commas.
//   - values that do not parse or lie out of range.
func TestGain(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		found fields
		want  audio.Gain
	}{
		"r128 wins": {
			found: fields{tagTrackGain: "-3 dB", tagR128Track: "0"},
			want:  audio.Gain{TrackGain: 5, TrackGainKnown: true},
		},
		"decimal comma": {
			found: fields{tagTrackGain: "-7,25 dB", tagTrackPeak: "0,75"},
			want:  audio.Gain{TrackGain: -7.25, TrackPeak: 0.75, TrackGainKnown: true, TrackPeakKnown: true},
		},
		"broken": {
			found: fields{
				tagTrackGain: "loud", tagTrackPeak: "-1", tagAlbumGain: "nan dB", tagAlbumPeak: "32767", tagR128Track: "99999",
			},
			want: audio.Gain{},
		},
		"out of range": {found: fields{tagTrackGain: "-80 dB", tagR128Album: "x"}, want: audio.Gain{}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, tt.found.gain())
		})
	}
}

// TestAddGain covers named texts, of which only those with the name of a loudness tag in any case count.
func TestAddGain(t *testing.T) {
	t.Parallel()

	found := make(fields)

	found.addGain("REPLAYGAIN_ALBUM_PEAK", "0.5")
	found.addGain("replaygain_album_peak", "0.7")
	found.addGain("title", "x")
	assert.Equal(t, fields{tagAlbumPeak: "0.5"}, found)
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
		{text: "256", want: 6, ok: true},
		{text: "-32768", want: -123, ok: true},
		{text: "32767", want: 32767.0/256 + 5, ok: true},
		{text: "32768"},
		{text: "-1.5"},
		{text: ""},
	}

	for _, test := range tests {
		got := parseR128(test.text)
		require.Equal(t, test.ok, got != nil, test.text)

		if test.ok {
			assert.InDelta(t, test.want, *got, 1e-12, test.text)
		}
	}
}
