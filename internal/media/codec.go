// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package media

// Codec is the format a stream arrives in, which says how to decode it. Each file format gofi
// tells apart by its extension has its own codec, so its label survives. The zero value is
// [CodecUnknown].
type Codec int

// Codecs.
const (
	// CodecUnknown is a format neither gofi nor ffmpeg is known to decode.
	CodecUnknown Codec = iota
	// CodecMP3 is MPEG audio layer III.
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
)

// labels are the codecs' labels for display.
var labels = map[Codec]string{
	CodecUnknown: "", CodecMP3: "MP3", CodecFLAC: "FLAC", CodecOgg: "VORBIS", CodecVorbis: "VORBIS",
	CodecOpus: "OPUS", CodecOggFLAC: "FLAC", CodecWAV: "WAV", CodecAAC: "AAC", CodecALAC: "ALAC",
	CodecM4A: "M4A", CodecM4B: "M4B", CodecMP4: "MP4", CodecWebM: "WEBM", CodecMKA: "MKA", CodecWMA: "WMA",
	CodecAIF: "AIF", CodecAIFF: "AIFF", CodecAPE: "APE", CodecWavPack: "WV",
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
