// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

import (
	"mime"
	"path"
	"strings"
)

// Codec is the format a stream arrives in, which says how to decode it. Each file format gofi
// tells apart by its extension has its own codec, so its label survives. The zero value is
// [CodecUnknown].
type Codec int

// Codecs.
const (
	// CodecUnknown is a format neither gofi nor ffmpeg is known to decode.
	CodecUnknown Codec = iota
	// CodecMP3 is MPEG audio named as MP3, which is Layer III in nearly every file and stream.
	CodecMP3
	// CodecFLAC is FLAC in its own container.
	CodecFLAC
	// CodecOgg is an Ogg stream whose codec its first page names: Vorbis unless it says
	// otherwise.
	CodecOgg
	// CodecVorbis is Vorbis in Ogg, as the first page of an Ogg stream names it.
	CodecVorbis
	// CodecOpus is Opus, in an .opus file or as the first page of an Ogg stream names it.
	CodecOpus
	// CodecOggFLAC is FLAC in Ogg, as the first page of an Ogg stream names it.
	CodecOggFLAC
	// CodecWAV is PCM in a WAV file.
	CodecWAV
	// CodecAAC is AAC in ADTS.
	CodecAAC
	// CodecALAC is Apple Lossless, as a server names it.
	CodecALAC
	// CodecM4A is audio in an MP4 file named .m4a.
	CodecM4A
	// CodecM4B is an audiobook in an MP4 file named .m4b.
	CodecM4B
	// CodecMP4 is audio in an MP4 file named .mp4.
	CodecMP4
	// CodecWebM is audio in WebM.
	CodecWebM
	// CodecMKA is audio in Matroska.
	CodecMKA
	// CodecWMA is Windows Media Audio.
	CodecWMA
	// CodecAIF is AIFF in a file named .aif.
	CodecAIF
	// CodecAIFF is AIFF in a file named .aiff.
	CodecAIFF
	// CodecAPE is Monkey's Audio.
	CodecAPE
	// CodecWavPack is WavPack.
	CodecWavPack
	// CodecMP2 is MPEG audio in a file named .mp2 or .mpa, which is Layer II in nearly every file.
	CodecMP2
)

// labels are the codecs' labels for display.
var labels = map[Codec]string{
	CodecUnknown: "", CodecMP3: "MP3", CodecFLAC: "FLAC", CodecOgg: "VORBIS", CodecVorbis: "VORBIS",
	CodecOpus: "OPUS", CodecOggFLAC: "FLAC", CodecWAV: "WAV", CodecAAC: "AAC", CodecALAC: "ALAC",
	CodecM4A: "M4A", CodecM4B: "M4B", CodecMP4: "MP4", CodecWebM: "WEBM", CodecMKA: "MKA", CodecWMA: "WMA",
	CodecAIF: "AIF", CodecAIFF: "AIFF", CodecAPE: "APE", CodecWavPack: "WV", CodecMP2: "MP2",
}

// fileFormats maps the extensions of the file formats ffmpeg decodes to their codecs.
var fileFormats = map[string]Codec{
	".aac": CodecAAC, ".m4a": CodecM4A, ".m4b": CodecM4B, ".mp4": CodecMP4,
	".webm": CodecWebM, ".mka": CodecMKA, ".wma": CodecWMA, ".aif": CodecAIF,
	".aiff": CodecAIFF, ".ape": CodecAPE, ".wv": CodecWavPack,
}

// types maps the media types servers send to the codec of their audio.
var types = map[string]Codec{
	"audio/flac":      CodecFLAC,
	"audio/x-flac":    CodecFLAC,
	"audio/mpeg":      CodecMP3,
	"audio/mp3":       CodecMP3,
	"audio/ogg":       CodecOgg,
	"audio/vorbis":    CodecOgg,
	"application/ogg": CodecOgg,
	"audio/wav":       CodecWAV,
	"audio/x-wav":     CodecWAV,
	"audio/wave":      CodecWAV,
	"audio/aac":       CodecAAC,
	"audio/aacp":      CodecAAC,
	"audio/x-aac":     CodecAAC,
	"audio/mp4":       CodecM4A,
	"audio/x-m4a":     CodecM4A,
	"audio/opus":      CodecOpus,
	"audio/webm":      CodecWebM,
	"audio/aiff":      CodecAIFF,
	"audio/x-aiff":    CodecAIFF,
	"audio/ape":       CodecAPE,
	"audio/x-ape":     CodecAPE,
	"audio/wavpack":   CodecWavPack,
	"audio/x-wavpack": CodecWavPack,
}

// String returns the codec's label for display, in upper case. The label names the codec gofi
// decodes it with, such as MP3 or VORBIS. Or it names the file format ffmpeg decodes, such as
// AAC or M4A.
//
// Returns:
//   - string: the label, or "" for [CodecUnknown].
func (c Codec) String() string {
	return labels[c]
}

// CodecForExtension returns the codec a file extension names, in any case.
//
// Parameters:
//   - ext: the extension with its dot, such as .flac.
//
// Returns:
//   - Codec: the codec, or [CodecUnknown].
func CodecForExtension(ext string) Codec {
	switch strings.ToLower(ext) {
	case ".mp3":
		return CodecMP3
	case ".mp2", ".mpa":
		return CodecMP2
	case ".flac":
		return CodecFLAC
	case ".ogg", ".oga":
		return CodecOgg
	case ".wav":
		return CodecWAV
	case ".opus":
		return CodecOpus
	default:
		return fileFormat(strings.ToLower(ext))
	}
}

// CodecForName returns the codec a file name or path names by its extension.
//
// Parameters:
//   - name: the name, such as track.flac.
//
// Returns:
//   - Codec: the codec, or [CodecUnknown].
func CodecForName(name string) Codec {
	return CodecForExtension(path.Ext(name))
}

// CodecForLabel returns the codec a label names, in any case. A label is a codec name or a file
// extension without its dot. Codec names are as servers report codecs and as
// [Codec.String] gives them.
//
// Parameters:
//   - label: the label, such as FLAC, vorbis or m4a.
//
// Returns:
//   - Codec: the codec, or [CodecUnknown].
func CodecForLabel(label string) Codec {
	label = strings.ToLower(strings.TrimSpace(label))

	switch label {
	case "vorbis":
		return CodecOgg
	case "alac":
		return CodecALAC
	case "":
		return CodecUnknown
	default:
		return CodecForExtension("." + label)
	}
}

// CodecExtension returns the extension a file of a codec is usually named with.
//
// Parameters:
//   - codec: the codec.
//
// Returns:
//   - string: the extension with its dot, such as .flac, or "" for a codec with none.
func CodecExtension(codec Codec) string {
	switch codec {
	case CodecMP3:
		return ".mp3"
	case CodecFLAC:
		return ".flac"
	case CodecOgg, CodecVorbis, CodecOggFLAC:
		return ".ogg"
	case CodecOpus:
		return ".opus"
	case CodecWAV:
		return ".wav"
	case CodecUnknown, CodecALAC:
		return ""
	default:
		return "." + strings.ToLower(codec.String())
	}
}

// fileFormat returns the codec of a file format ffmpeg decodes, by its extension.
//
// Parameters:
//   - ext: the extension with its dot, in lower case.
//
// Returns:
//   - Codec: the codec, or [CodecUnknown].
func fileFormat(ext string) Codec {
	return fileFormats[ext]
}

// CodecForMIME returns the codec of the audio a media type names, with any parameters and in any
// case.
//
// Parameters:
//   - contentType: the media type, such as a Content-Type header.
//
// Returns:
//   - Codec: the codec, or [CodecUnknown] for a type that is not audio gofi knows.
func CodecForMIME(contentType string) Codec {
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return CodecUnknown
	}

	return types[strings.ToLower(mediaType)]
}
