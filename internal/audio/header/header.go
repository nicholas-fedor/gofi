// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package header

import (
	"context"
	"errors"
	"fmt"
	"io"
)

// Info is how a stream header says a file is encoded. Each field is its zero value when the
// header does not give it.
type Info struct {
	// Codec names the codec in upper case: FLAC, WAV, MP3, VORBIS, OPUS, ALAC or AAC.
	Codec string
	// BitDepth is the number of bits per sample, such as 16 or 24. Lossy codecs have none.
	BitDepth int
	// SampleRate is the number of samples per second the stream decodes to, such as 44100.
	SampleRate int
	// InputRate is the sample rate of the audio before it was encoded, which only Opus headers
	// record. Opus always decodes to 48 kHz, whatever its input was.
	InputRate int
	// Samples is how many samples a channel the stream holds, as its header says, or 0 when the
	// header does not say. The headers that say are a FLAC STREAMINFO block and the Xing, Info or
	// VBRI header of an MP3.
	Samples int64
}

// source reads one file's header within a budget, so a probe never reads more than a few KB.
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
	// codecMP3 names MPEG-1, MPEG-2 and MPEG-2.5 audio layer III.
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
	// maxRead is the most bytes one probe reads. The largest single read is the MP3 frame
	// search window.
	maxRead = 8 << 10
	// maxBoxes is the most MP4 box headers one probe reads. An audio file's boxes nest five
	// deep to reach the sample description, with a handful of siblings at each level.
	maxBoxes = 64
	// maxSampleRate is the highest sample rate a header may declare. FLAC's 20-bit field allows
	// up to 1,048,575 Hz.
	maxSampleRate = 1 << 20
	// maxBitDepth is the highest bit depth a header may declare.
	maxBitDepth = 64
	// sniffSize is how many bytes identify a container: a RIFF WAVE header is the longest.
	sniffSize = 12
)

// ID3v2 tags, which MP3 files and some FLAC files start with.
const (
	// id3Magic starts an ID3v2 tag.
	id3Magic = "ID3"
	// id3HeaderSize is the size of an ID3v2 tag header, and of its optional footer.
	id3HeaderSize = 10
	// id3FlagsAt is the offset of the flags byte in an ID3v2 header.
	id3FlagsAt = 5
	// id3SizeAt is the offset of the four-byte synchsafe tag size in an ID3v2 header.
	id3SizeAt = 6
	// id3FooterFlag marks an ID3v2 tag that ends with a footer.
	id3FooterFlag = 0x10
	// synchsafeBits is how many bits each byte of a synchsafe integer holds.
	synchsafeBits = 7
	// synchsafeMask finds the bit that a synchsafe byte must leave clear.
	synchsafeMask = 0x80
)

// ErrUnrecognized is returned by [Probe] for a file whose stream header is missing, truncated,
// invalid, or of a format the probe does not read.
var ErrUnrecognized = errors.New("unrecognized audio header")

// Probe reads how src is encoded from its stream header, without decoding any audio. It
// recognizes the container by its first bytes, after an ID3v2 tag if there is one. So a file
// whose name has the wrong extension still reads correctly. A file with no other signature is
// read as MP3. The probe reads at most a few KB, and only checks ctx before it starts.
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

	tag, err := in.readUpTo(0, id3HeaderSize)
	if err != nil {
		return Info{}, err
	}

	start := ID3Size(tag)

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

// ID3Size returns the size of the ID3v2 tag that head starts with, which is where the audio
// after it starts. Bytes that start like a tag but give a size that is not synchsafe are no tag.
//
// Parameters:
//   - head: the start of a file, of which the first 10 bytes are read.
//
// Returns:
//   - int64: the tag's size, its footer included, or 0 when head starts with no tag.
func ID3Size(head []byte) int64 {
	if len(head) < id3HeaderSize || !has(head, 0, id3Magic) {
		return 0
	}

	var size int64

	for _, digit := range head[id3SizeAt:id3HeaderSize] {
		// A set high bit means this is not a synchsafe size, so not a tag.
		if digit&synchsafeMask != 0 {
			return 0
		}

		size = size<<synchsafeBits | int64(digit)
	}

	size += id3HeaderSize
	if head[id3FlagsAt]&id3FooterFlag != 0 {
		size += id3HeaderSize
	}

	return size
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
		return s.mp3(start)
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

// has reports whether b holds magic at offset at.
//
// Parameters:
//   - b: the bytes.
//   - at: the offset of magic in b.
//   - magic: the bytes to look for.
//
// Returns:
//   - bool: true when b is long enough and holds magic at at.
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
