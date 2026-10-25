// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ffmpeg

import (
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/audio/codecs"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/media"
)

// Support names what decodes a codec: gofi itself, ffmpeg, or nothing until ffmpeg is installed.
type Support int

// What decodes a codec. SupportUnknown is the zero value.
const (
	// SupportUnknown means the codec is not known, so neither gofi nor ffmpeg is sure to decode it.
	SupportUnknown Support = iota
	// SupportNative means gofi decodes the codec itself.
	SupportNative
	// SupportFFmpeg means ffmpeg decodes the codec.
	SupportFFmpeg
	// SupportNeedsFFmpeg means only ffmpeg decodes the codec, and it is not installed.
	SupportNeedsFFmpeg
)

// String names the decoder for display.
//
// Returns:
//   - string: native, ffmpeg, needs ffmpeg or unknown.
func (d Support) String() string {
	switch d {
	case SupportNative:
		return "native"
	case SupportFFmpeg:
		return "ffmpeg"
	case SupportNeedsFFmpeg:
		return "needs ffmpeg"
	case SupportUnknown:
		return "unknown"
	default:
		return fmt.Sprintf("support(%d)", int(d))
	}
}

// SupportFor reports what decodes the codec a label names, such as a station's stored codec or a
// track's format.
//
// Parameters:
//   - label: the label, as [codecs.ForLabel] reads it.
//   - ff: ffmpeg, or nil when it is not used.
//
// Returns:
//   - Support: what decodes the codec.
func SupportFor(label string, ff *Decoder) Support {
	codec := codecs.ForLabel(label)

	switch {
	case codec == media.CodecUnknown:
		return SupportUnknown
	case decode.Native(codec):
		return SupportNative
	case ff == nil:
		return SupportNeedsFFmpeg
	default:
		return SupportFFmpeg
	}
}
