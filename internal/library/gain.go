// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"strconv"
	"strings"

	"github.com/dhowden/tag"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// The names of the loudness tags, in lower case. ReplayGain tags are Vorbis comments in FLAC,
// Ogg and Opus files, TXXX frames in MP3 files and freeform atoms
// (----:com.apple.iTunes:replaygain_*) in MP4 files. R128 tags are Opus comments.
const (
	// tagTrackGain is the track gain, such as "-7.10 dB".
	tagTrackGain = "replaygain_track_gain"
	// tagTrackPeak is the track peak, such as "0.988831".
	tagTrackPeak = "replaygain_track_peak"
	// tagAlbumGain is the album gain.
	tagAlbumGain = "replaygain_album_gain"
	// tagAlbumPeak is the album peak.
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
	// r128Offset converts a gain relative to the R128 reference of -23 LUFS to one relative to
	// the ReplayGain reference of -18 LUFS, which is 5 dB louder.
	r128Offset = 5
)

// readGain reads a file's ReplayGain data from its tags. An Opus file's R128 gains win over
// ReplayGain tags, because the Opus format defines only the R128 ones. Tags that do not parse
// count as missing.
//
// Parameters:
//   - meta: the file's tags.
//
// Returns:
//   - playback.Gain: the gain data, with every value missing for a file without loudness tags.
func readGain(meta tag.Metadata) playback.Gain {
	fields := gainFields(meta.Raw())

	trackGain, albumGain := parseDB(fields[tagTrackGain]), parseDB(fields[tagAlbumGain])

	if r128, ok := parseR128(fields[tagR128Track]); ok {
		trackGain = &r128
	}

	if r128, ok := parseR128(fields[tagR128Album]); ok {
		albumGain = &r128
	}

	return playback.NewGain(trackGain, parsePeak(fields[tagTrackPeak]), albumGain, parsePeak(fields[tagAlbumPeak]))
}

// gainFields collects the loudness tags of a file's raw tags, by their lower-case names. Vorbis
// comments arrive with lower-case names and MP4 freeform atoms with the names they were written
// with, both as text. ID3v2 TXXX frames arrive under TXXX keys, with the tag's name as their
// description.
//
// Parameters:
//   - raw: the raw tags, as [tag.Metadata.Raw] gives them.
//
// Returns:
//   - map[string]string: the text of each loudness tag that is set.
func gainFields(raw map[string]any) map[string]string {
	fields := make(map[string]string)

	for key, value := range raw {
		var text string

		name := strings.ToLower(key)

		switch typed := value.(type) {
		case string:
			text = typed
		case *tag.Comm:
			if !strings.HasPrefix(key, "TXX") {
				continue
			}

			name, text = strings.ToLower(typed.Description), typed.Text
		default:
			continue
		}

		switch name {
		case tagTrackGain, tagTrackPeak, tagAlbumGain, tagAlbumPeak, tagR128Track, tagR128Album:
			// The tag library leaves an MP4 value's 4-byte locale, which is NUL bytes, in front,
			// and an ID3v2.4 frame's NUL terminator behind.
			fields[name] = strings.TrimSpace(strings.Trim(text, "\x00"))
		default:
		}
	}

	return fields
}

// parseDB parses a ReplayGain gain, such as "-7.10 dB" or "+3.2". A decimal comma is accepted.
//
// Parameters:
//   - text: the tag's text.
//
// Returns:
//   - *float64: the gain in dB, or nil when text is not one.
func parseDB(text string) *float64 {
	text = strings.TrimSpace(text)

	if strings.HasSuffix(strings.ToLower(text), "db") {
		text = strings.TrimSpace(text[:len(text)-len("db")])
	}

	return parseNumber(text)
}

// parsePeak parses a ReplayGain peak, such as "0.988831".
//
// Parameters:
//   - text: the tag's text.
//
// Returns:
//   - *float64: the peak, or nil when text is not a number.
func parsePeak(text string) *float64 {
	return parseNumber(strings.TrimSpace(text))
}

// parseNumber parses a decimal number, with a decimal comma when the number has no point.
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

	number, err := strconv.ParseFloat(text, 64)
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
//   - float64: the gain in dB at the ReplayGain reference, or 0.
//   - bool: whether text is an R128 gain.
func parseR128(text string) (float64, bool) {
	steps, err := strconv.ParseInt(strings.TrimSpace(text), 10, 16)
	if err != nil {
		return 0, false
	}

	return float64(steps)/r128Steps + r128Offset, true
}
