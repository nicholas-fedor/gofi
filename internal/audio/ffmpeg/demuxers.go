// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ffmpeg

import (
	"maps"
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/media"
)

// demuxers are the ffmpeg demuxers that read each codec gofi may hand ffmpeg, the formats gofi
// decodes itself included. ffmpeg's format_whitelist matches any of a demuxer's names, so mov
// covers MP4 and its kin, and matroska covers WebM. AAC arrives as ADTS or, from an HLS station,
// in an MPEG transport stream. An unknown codec names no demuxer. The exhaustive linter fails on a
// codec missing here, and the test fails on one without a demuxer.
var demuxers = map[media.Codec][]string{
	media.CodecUnknown: nil, media.CodecMP3: {"mp3"}, media.CodecFLAC: {"flac"}, media.CodecWAV: {"wav"},
	media.CodecOgg: {"ogg"}, media.CodecVorbis: {"ogg"}, media.CodecOpus: {"ogg"}, media.CodecOggFLAC: {"ogg"},
	media.CodecAAC: {"aac", "mpegts"}, media.CodecALAC: {"mov"}, media.CodecM4A: {"mov"},
	media.CodecM4B: {"mov"}, media.CodecMP4: {"mov"}, media.CodecWebM: {"matroska"},
	media.CodecMKA: {"matroska"}, media.CodecWMA: {"asf"}, media.CodecAIF: {"aiff"},
	media.CodecAIFF: {"aiff"}, media.CodecAPE: {"ape"}, media.CodecWavPack: {"wv"},
}

// formatWhitelist is the -format_whitelist every ffmpeg run gets: the demuxers of every codec,
// each named once, in order. Only those may read what gofi hands ffmpeg, which keeps the rest of
// its demuxers, such as HLS's, out of reach of a file that claims to be one.
var formatWhitelist = whitelist(demuxers)

// whitelist joins the demuxers of every codec into a -format_whitelist.
//
// Parameters:
//   - byCodec: the demuxers of each codec.
//
// Returns:
//   - string: the demuxers' names, each once, in order, separated by commas.
func whitelist(byCodec map[media.Codec][]string) string {
	var names []string

	for codecNames := range maps.Values(byCodec) {
		names = append(names, codecNames...)
	}

	slices.Sort(names)

	return strings.Join(slices.Compact(names), ",")
}
