// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"net/http"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// Limits on what a station says about itself.
const (
	// maxText is the most bytes kept of a station's name, genre or description. The values come
	// from the station's server, so they are bounded before they reach the screen and the
	// database.
	maxText = 200
	// maxKbps is the highest bitrate taken as real, above any audio a station streams.
	maxKbps = 100_000
)

// streamInfo reads what a station says about its stream from its response headers.
//
// Parameters:
//   - header: the response headers.
//   - name: the stream's name, whose extension gives the codec.
//   - metaint: the icy-metaint value, or 0 when the station sends no ICY metadata.
//
// Returns:
//   - playback.Stream: the stream's details, each its zero value when the station does not say.
func streamInfo(header http.Header, name string, metaint int) playback.Stream {
	return playback.Stream{
		Name:        CleanText(header.Get("Icy-Name")),
		Genre:       CleanText(header.Get("Icy-Genre")),
		Description: CleanText(header.Get("Icy-Description")),
		Format: media.Format{
			Codec: audio.CodecLabel(name), BitDepth: 0, SampleRate: 0, Bitrate: bitrate(header.Get("Icy-Br")),
		},
		Variable: audio.CodecForName(name) == audio.CodecFLAC,
		ICY:      metaint > 0,
	}
}

// bitrate reads an icy-br value in kbps. Some servers repeat it, as in 128,128, or pad it.
//
// Parameters:
//   - value: the header value.
//
// Returns:
//   - int: the bitrate, or 0 when the value holds none.
func bitrate(value string) int {
	first, _, _ := strings.Cut(value, ",")

	kbps, err := strconv.Atoi(strings.TrimSpace(first))
	if err != nil || kbps <= 0 || kbps > maxKbps {
		return 0
	}

	return kbps
}

// CleanText makes text a station or a station directory sends safe to show and store: valid
// UTF-8, without control characters such as the escapes that would drive a terminal, with runs
// of spaces joined, and at most 200 bytes. A value that is not UTF-8 is read as Latin-1, which
// many stations send.
//
// Parameters:
//   - value: the text, as the station or the directory sent it, such as a header value.
//
// Returns:
//   - string: the text, or "" when nothing printable is left.
func CleanText(value string) string {
	if !utf8.ValidString(value) {
		latin1 := make([]rune, 0, len(value))
		for i := range len(value) {
			latin1 = append(latin1, rune(value[i]))
		}

		value = string(latin1)
	}

	value = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}

		return r
	}, value)

	value = strings.Join(strings.Fields(value), " ")

	// Whole runes come off the end, so the text stays valid UTF-8.
	for len(value) > maxText {
		_, size := utf8.DecodeLastRuneInString(value)

		value = value[:len(value)-size]
	}

	return strings.TrimSpace(value)
}
