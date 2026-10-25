// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package codecs

import (
	"bytes"

	"github.com/nicholas-fedor/gofi/internal/media"
)

// The first page of an Ogg stream, which names its codec.
const (
	// SniffSize is enough of an Ogg stream's start for [Sniff]: the page header, the
	// longest segment table, and the codec's magic.
	SniffSize = oggPageHeader + oggMaxSegments + oggMagicSize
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

// Sniff returns the codec inside an Ogg stream from its start. An Ogg extension or media type
// says only that the stream is Ogg, which holds Vorbis, Opus or FLAC. A start too short or too
// damaged to tell is Vorbis, for the Vorbis decoder to read or refuse.
//
// Parameters:
//   - head: up to [SniffSize] bytes of the stream's start.
//
// Returns:
//   - media.Codec: [media.CodecVorbis], [media.CodecOpus] or [media.CodecOggFLAC].
func Sniff(head []byte) media.Codec {
	if len(head) <= oggSegmentsAt || !bytes.HasPrefix(head, oggPageMagic) {
		return media.CodecVorbis
	}

	packet := head[min(len(head), oggPageHeader+int(head[oggSegmentsAt])):]

	switch {
	case bytes.HasPrefix(packet, opusHeadMagic):
		return media.CodecOpus
	case bytes.HasPrefix(packet, oggFLACMagic):
		return media.CodecOggFLAC
	default:
		return media.CodecVorbis
	}
}
