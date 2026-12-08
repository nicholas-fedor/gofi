// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package header

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/nicholas-fedor/mp3-decoder/container"
)

// Info is how a stream header says a file is encoded. Each field is its zero value when the
// header does not give it.
type Info struct {
	// Codec is the codec's name in upper case: "FLAC", "WAV", "MP1", "MP2", "MP3", "VORBIS",
	// "OPUS", "ALAC" or "AAC".
	Codec string
	// BitDepth is the number of bits per sample, such as 16 or 24. Lossy codecs have none.
	BitDepth int
	// SampleRate is the number of samples per second the stream decodes to, such as 44100.
	SampleRate int
	// InputRate is the sample rate of the audio before it was encoded, which only Opus headers
	// record. Opus always decodes to 48 kHz, whatever its input was.
	InputRate int
	// Samples is how many samples the stream has for each channel, as its header says, or 0 when
	// the header does not say.
	//
	// The headers that say are a FLAC STREAMINFO block and the Xing, Info or VBRI tag of an MP3.
	// An MP3 tag that gives the encoder delay and padding counts only the encoded audio.
	Samples int64
}

// source reads one file's header within a budget, which limits a probe to a few KB.
type source struct {
	// src is the file.
	src io.ReaderAt
	// left is how many more bytes the probe may read.
	left int
	// boxes is how many more MP4 box headers the probe may read.
	boxes int
}

// Codec names, as [Info.Codec] holds them.
const (
	// codecFLAC names FLAC.
	codecFLAC = "FLAC"
	// codecWAV names PCM and other audio in a WAV file.
	codecWAV = "WAV"
	// codecMP1 names MPEG audio Layer I.
	codecMP1 = "MP1"
	// codecMP2 names MPEG audio Layer II.
	codecMP2 = "MP2"
	// codecMP3 names MPEG audio Layer III.
	codecMP3 = "MP3"
	// codecVorbis names Vorbis.
	codecVorbis = "VORBIS"
	// codecOpus names Opus.
	codecOpus = "OPUS"
	// codecALAC names the Apple Lossless codec.
	codecALAC = "ALAC"
	// codecAAC names AAC in an MP4 file.
	codecAAC = "AAC"
)

// Limits on what a probe reads and accepts.
const (
	// maxRead is the most bytes one probe reads. The largest single read is the window searched
	// for an MPEG audio frame.
	maxRead = 8 << 10
	// maxBoxes is the most MP4 box headers one probe reads. An audio file's boxes nest five
	// deep to reach the sample description, with a few siblings at each level.
	maxBoxes = 64
	// maxSampleRate is the highest sample rate a header may declare. FLAC's 20-bit field allows
	// up to 1,048,575 Hz.
	maxSampleRate = 1 << 20
	// maxBitDepth is the highest bit depth a header may declare.
	maxBitDepth = 64
	// sniffSize is how many bytes identify a container: a RIFF WAVE header is the longest.
	sniffSize = 12
)

// ErrUnrecognized is returned by [Probe] for a file whose stream header is missing, truncated,
// invalid, or of a format the probe does not read.
var ErrUnrecognized = errors.New("unrecognized audio header")

// Probe reads how a file is encoded from its stream header, without decoding any audio. It
// recognizes the container by its first bytes, after an ID3v2 tag if there is one. A file whose
// name has the wrong extension is still read as the format it has. A file with no other signature
// is read as MPEG audio. The probe reads at most a few KB, and only checks ctx before it starts.
//
// Parameters:
//   - ctx: checked before any data is read.
//   - src: the file.
//
// Returns:
//   - Info: the format, with the fields the header does not give at their zero values.
//   - error: [ErrUnrecognized], ctx's error, or the read failure.
func Probe(ctx context.Context, src io.ReaderAt) (Info, error) {
	err := ctx.Err()
	if err != nil {
		return Info{}, fmt.Errorf("probe header: %w", err)
	}

	in := &source{src: src, left: maxRead, boxes: maxBoxes}

	tag, err := in.readUpTo(0, container.ID3v2HeaderSize)
	if err != nil {
		return Info{}, err
	}

	start := int64(container.ID3v2Size(tag))

	magic, err := in.readUpTo(start, sniffSize)
	if err != nil {
		return Info{}, err
	}

	info, err := in.parse(start, magic)
	if err != nil {
		return Info{}, err
	}

	if !plausible(info) {
		return Info{}, fmt.Errorf("%w: implausible %s format, %d-bit at %d Hz", ErrUnrecognized,
			info.Codec, info.BitDepth, info.SampleRate)
	}

	return info, nil
}

// parse reads the header of the container that magic identifies.
//
// Parameters:
//   - start: the offset of the container, past any ID3v2 tag.
//   - magic: up to 12 bytes at start.
//
// Returns:
//   - Info: the format.
//   - error: [ErrUnrecognized], or the read failure.
func (s *source) parse(start int64, magic []byte) (Info, error) {
	switch {
	case has(magic, 0, flacMagic):
		return s.flac(start + int64(len(flacMagic)))
	case has(magic, 0, riffMagic) && has(magic, riffFormAt, waveMagic):
		return s.wav(start + sniffSize)
	case has(magic, 0, OggMagic):
		return s.ogg(start)
	case has(magic, boxTypeAt, ftypType):
		return s.mp4(start)
	default:
		return s.mpeg(start)
	}
}

// read returns the length bytes at off.
//
// Parameters:
//   - off: the offset in the file.
//   - length: how many bytes to read.
//
// Returns:
//   - []byte: the bytes.
//   - error: [ErrUnrecognized] for a negative offset, a read past the probe's budget or a file
//     that ends first, or the read failure.
func (s *source) read(off int64, length int) ([]byte, error) {
	buf, err := s.readUpTo(off, length)
	if err != nil {
		return nil, err
	}

	if len(buf) < length {
		return nil, fmt.Errorf("%w: file ends inside its header", ErrUnrecognized)
	}

	return buf, nil
}

// readUpTo returns up to length bytes at off, fewer when the file ends first. The end of the
// file is not an error, so no [io.EOF] escapes the probe.
//
// Parameters:
//   - off: the offset in the file.
//   - length: the most bytes to read.
//
// Returns:
//   - []byte: the bytes.
//   - error: [ErrUnrecognized] for a negative offset or a read past the probe's budget, or the
//     read failure.
func (s *source) readUpTo(off int64, length int) ([]byte, error) {
	switch {
	case off < 0:
		return nil, fmt.Errorf("%w: header points before the file", ErrUnrecognized)
	case length > s.left:
		return nil, fmt.Errorf("%w: header runs past the %d bytes a probe reads", ErrUnrecognized, maxRead)
	default:
	}

	s.left -= length

	buf := make([]byte, 0, length)[:length]

	got, err := s.src.ReadAt(buf, off)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, fmt.Errorf("read header: %w", err)
	}

	return buf[:got], nil
}

// has reports whether bytes hold a magic number at an offset.
//
// Parameters:
//   - b: the bytes.
//   - at: the offset of magic in b.
//   - magic: the bytes to look for.
//
// Returns:
//   - bool: whether the magic number fits in the bytes at the offset and is there.
func has(b []byte, at int, magic string) bool {
	return len(b) >= at+len(magic) && string(b[at:at+len(magic)]) == magic
}

// plausible reports whether info describes a stream that could exist, which keeps a corrupt
// header from reaching the display.
//
// Parameters:
//   - info: the format a header declared.
//
// Returns:
//   - bool: true when info names a codec and its numbers are in range.
func plausible(info Info) bool {
	return info.Codec != "" &&
		info.SampleRate >= 0 && info.SampleRate <= maxSampleRate &&
		info.InputRate >= 0 && info.InputRate <= maxSampleRate &&
		info.BitDepth >= 0 && info.BitDepth <= maxBitDepth
}
