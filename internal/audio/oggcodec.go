// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

import (
	"bytes"
)

// The first page of an Ogg stream, which names its codec.
const (
	// OggHeadSize is enough of an Ogg stream's start for [OggCodec]: the page header, the
	// longest segment table, and the codec's magic.
	OggHeadSize = oggPageHeader + oggMaxSegments + oggMagicSize
	// oggPageHeader is the size of a page header before its segment table.
	oggPageHeader = 27
	// oggSegmentsAt is the offset of the number of entries in the segment table.
	oggSegmentsAt = 26
	// oggMaxSegments is the longest segment table.
	oggMaxSegments = 255
	// oggMagicSize is the longest codec magic.
	oggMagicSize = 8
)

// Codec magic at the start of the first packet of an Ogg stream.
var (
	// oggPageMagic starts every Ogg page.
	oggPageMagic = []byte("OggS")
	// opusHeadMagic starts an Opus identification header.
	opusHeadMagic = []byte("OpusHead")
	// oggFLACMagic starts the first packet of FLAC in Ogg.
	oggFLACMagic = []byte("\x7fFLAC")
)

// OggCodec returns the codec of an Ogg stream from its start. A ".ogg" name or an audio/ogg
// media type says only that the stream is Ogg, which holds Vorbis, Opus or FLAC, and gofi
// decodes only Vorbis in Ogg itself. Opus and FLAC in Ogg go to ffmpeg.
//
// Parameters:
//   - head: the stream's first bytes, [OggHeadSize] or fewer.
//
// Returns:
//   - Codec: [CodecFFmpeg] for Opus or FLAC, or [CodecVorbis] for Vorbis or a start too short or
//     damaged to tell, for the Vorbis decoder to read or refuse.
func OggCodec(head []byte) Codec {
	if len(head) <= oggSegmentsAt || !bytes.HasPrefix(head, oggPageMagic) {
		return CodecVorbis
	}

	packet := head[min(len(head), oggPageHeader+int(head[oggSegmentsAt])):]

	if bytes.HasPrefix(packet, opusHeadMagic) || bytes.HasPrefix(packet, oggFLACMagic) {
		return CodecFFmpeg
	}

	return CodecVorbis
}
