// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/format"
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
//   - codec: the stream's codec.
//   - metaint: the icy-metaint value, or 0 when the station sends no ICY metadata.
//
// Returns:
//   - audio.Live: the stream's details, each its zero value when the station does not say.
func streamInfo(header http.Header, codec audio.Codec, metaint int) audio.Live {
	return audio.Live{
		Name:        format.CleanText(header.Get("Icy-Name"), maxText),
		Genre:       format.CleanText(header.Get("Icy-Genre"), maxText),
		Description: format.CleanText(header.Get("Icy-Description"), maxText),
		Format: audio.Format{
			Codec: codec.String(), BitDepth: 0, SampleRate: 0, Bitrate: bitrate(header.Get("Icy-Br")),
		},
		Variable: codec == audio.CodecFLAC,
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
