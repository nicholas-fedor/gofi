// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tags

import (
	"cmp"
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// The names of the loudness tags, in lower case. ReplayGain tags are Vorbis comments in FLAC, Ogg,
// and Opus files, TXXX frames in MP3 files, and freeform atoms
// ("----:com.apple.iTunes:replaygain_*") in MP4 files. R128 tags are Opus comments.
const (
	// tagTrackGain is the track gain, such as "-7.10 dB".
	tagTrackGain = "replaygain_track_gain"
	// tagTrackPeak is the track peak, such as "0.988831".
	tagTrackPeak = "replaygain_track_peak"
	// tagAlbumGain holds the album's gain in dB.
	tagAlbumGain = "replaygain_album_gain"
	// tagAlbumPeak holds the album's highest sample level.
	tagAlbumPeak = "replaygain_album_peak"
	// tagR128Track is an Opus track gain in Q7.8 dB, relative to -23 LUFS.
	tagR128Track = "r128_track_gain"
	// tagR128Album is an Opus album gain in Q7.8 dB, relative to -23 LUFS.
	tagR128Album = "r128_album_gain"
)

// R128 gain conversion.
const (
	// r128Steps is the number of Q7.8 steps in one dB.
	r128Steps = 256
	// r128Offset converts a gain relative to the R128 reference of -23 LUFS to one relative to the
	// ReplayGain reference of -18 LUFS, which is 5 dB louder.
	r128Offset = 5
)

// addGain sets a loudness field, unless the text is "" or the field is set.
//
// Parameters:
//   - name: the tag's name, in any case. A name other than a loudness tag's is left out.
//   - text: the text.
func (f fields) addGain(name, text string) {
	name = strings.ToLower(name)

	switch name {
	case tagTrackGain, tagTrackPeak, tagAlbumGain, tagAlbumPeak, tagR128Track, tagR128Album:
		f.add(name, text)
	default:
	}
}

// gain returns the ReplayGain data in the fields. An Opus file's R128 gains win over ReplayGain tags,
// because the Opus format defines only the R128 ones. Tags that do not parse count as missing.
//
// Returns:
//   - audio.Gain: the gain data, with every value missing for a file without loudness tags.
func (f fields) gain() audio.Gain {
	return audio.NewGain(
		cmp.Or(parseR128(f.text(tagR128Track)), parseDB(f.text(tagTrackGain))), parseNumber(f.text(tagTrackPeak)),
		cmp.Or(parseR128(f.text(tagR128Album)), parseDB(f.text(tagAlbumGain))), parseNumber(f.text(tagAlbumPeak)),
	)
}

// parseDB parses a ReplayGain gain, such as "-7.10 dB" or "+3.2", or one with a decimal comma.
//
// Parameters:
//   - text: the tag's text.
//
// Returns:
//   - *float64: the gain in dB, or nil when text is not one.
func parseDB(text string) *float64 {
	if strings.HasSuffix(strings.ToLower(text), "db") {
		text = text[:len(text)-len("db")]
	}

	return parseNumber(text)
}

// parseNumber parses a decimal number, such as the peak "0.988831". A number without a point can have a decimal
// comma.
//
// Parameters:
//   - text: the number.
//
// Returns:
//   - *float64: the number, or nil when text is not one.
func parseNumber(text string) *float64 {
	if !strings.Contains(text, ".") {
		text = strings.Replace(text, ",", ".", 1)
	}

	number, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil {
		return nil
	}

	return &number
}

// parseR128 parses an R128 gain, a signed 16-bit count of 1/256 dB relative to -23 LUFS, and
// converts it to a ReplayGain gain relative to -18 LUFS.
//
// Parameters:
//   - text: the tag's text, such as "-1234".
//
// Returns:
//   - *float64: the gain in dB at the ReplayGain reference, or nil when text is not an R128 gain.
func parseR128(text string) *float64 {
	steps, err := strconv.ParseInt(text, 10, 16)
	if err != nil {
		return nil
	}

	return new(float64(steps)/r128Steps + r128Offset)
}
