// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

import (
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/audio/codecs"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/media"
)

// Decoder names what decodes a codec: gofi itself, ffmpeg, or nothing until ffmpeg is installed.
type Decoder int

// Decoders. DecoderUnknown is the zero value.
const (
	// DecoderUnknown means the codec is not known, so neither gofi nor ffmpeg is sure to decode it.
	DecoderUnknown Decoder = iota
	// DecoderNative means gofi decodes the codec itself.
	DecoderNative
	// DecoderFFmpeg means ffmpeg decodes the codec.
	DecoderFFmpeg
	// DecoderNeedsFFmpeg means only ffmpeg decodes the codec, and it is not installed.
	DecoderNeedsFFmpeg
)

// String names the decoder for display.
//
// Returns:
//   - string: native, ffmpeg, needs ffmpeg or unknown.
func (d Decoder) String() string {
	switch d {
	case DecoderNative:
		return "native"
	case DecoderFFmpeg:
		return "ffmpeg"
	case DecoderNeedsFFmpeg:
		return "needs ffmpeg"
	case DecoderUnknown:
		return "unknown"
	default:
		return fmt.Sprintf("decoder(%d)", int(d))
	}
}

// DecoderFor reports what decodes the codec a label names, such as a station's stored codec or a
// track's format.
//
// Parameters:
//   - label: the label, as [codecs.ForLabel] reads it.
//   - ff: ffmpeg, or nil when it is not used.
//
// Returns:
//   - Decoder: what decodes the codec.
func DecoderFor(label string, ff *FFmpeg) Decoder {
	codec := codecs.ForLabel(label)

	switch {
	case codec == media.CodecUnknown:
		return DecoderUnknown
	case decode.Native(codec):
		return DecoderNative
	case ff == nil:
		return DecoderNeedsFFmpeg
	default:
		return DecoderFFmpeg
	}
}
