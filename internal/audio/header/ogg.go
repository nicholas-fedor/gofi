// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package header

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"iter"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// OggPage is the start of one page of an Ogg stream, up to the bytes read of it.
type OggPage struct {
	// Lacing is the segment table, the length of each segment of the body in order. It is nil when
	// the bytes end inside the table.
	Lacing []byte
	// Body is as much of the page's segments, one after another.
	Body []byte
	// Length is the whole page's length, its header and segment table included, or 0 when the bytes
	// end inside the segment table.
	Length int
	// Serial is the serial number of the logical stream the page belongs to.
	Serial uint32
	// Version is the stream structure version, which is 0.
	Version byte
	// Flags is the header type, which says whether the page continues a packet, begins a logical
	// stream, or ends one.
	Flags byte
}

// Ogg page layout, after RFC 3533.
const (
	// OggMagic starts every Ogg page.
	OggMagic = "OggS"
	// SniffSize is enough of a file's start for [Sniff]. It takes the first page's header, the longest
	// segment table, and the longest identification magic.
	SniffSize = oggPageHeaderSize + oggMaxSegments + oggMaxMagic
	// oggPageHeaderSize is the size of a page header before its segment table.
	oggPageHeaderSize = 27
	// oggVersionAt is the offset of the stream structure version.
	oggVersionAt = 4
	// oggFlagsAt is the offset of the header type flags.
	oggFlagsAt = 5
	// oggSerialAt is the offset of the logical stream's serial number.
	oggSerialAt = 14
	// oggSegmentsAt is the offset of the number of entries in the segment table.
	oggSegmentsAt = 26
	// oggMaxSegments is the most entries a segment table has.
	oggMaxSegments = 255
	// oggLastLacing is the lacing value of a segment that a packet continues past.
	oggLastLacing = 255
	// oggContinuesPacket flags a page that starts with the rest of the packet before it.
	oggContinuesPacket = 0x01
	// oggBeginsStream flags the first page of a logical stream.
	oggBeginsStream = 0x02
	// oggMaxMagic is the longest identification magic a codec's first packet starts with.
	oggMaxMagic = 8
	// identSize is how much of the first packet is read. That is a whole Vorbis identification
	// header, and more than an Opus one.
	identSize = 30
)

// Identification headers.
const (
	// oggFLACMagic starts the first packet of FLAC in Ogg.
	oggFLACMagic = "\x7fFLAC"
	// oggFLACMappingSize is the size of what comes in that packet before the start of the FLAC stream.
	oggFLACMappingSize = 9
	// vorbisMagic starts a Vorbis identification header, with the packet type and then "vorbis".
	vorbisMagic = "\x01vorbis"
	// vorbisSize is how much of the identification header the probe reads.
	vorbisSize = 16
	// vorbisVersionAt is the offset of the Vorbis version, which is 0.
	vorbisVersionAt = 7
	// vorbisRateAt is the offset of the 32-bit sample rate.
	vorbisRateAt = 12
	// opusMagic starts an Opus identification header.
	opusMagic = "OpusHead"
	// opusSize is the size of an Opus identification header for one or two channels.
	opusSize = 19
	// opusVersionAt is the offset of the version, whose top four bits are the major version.
	opusVersionAt = 8
	// opusMajorShift moves the major version to the bottom of the version byte.
	opusMajorShift = 4
	// opusInputRateAt is the offset of the 32-bit sample rate of the input before encoding.
	opusInputRateAt = 12
	// opusRate is the sample rate every Opus stream decodes to.
	opusRate = 48_000
)

// ParseOggPage reads the page at the start of a buffer, as much of the page as the buffer has.
//
// Parameters:
//   - buf: bytes that may start with an Ogg page.
//
// Returns:
//   - OggPage: the page.
//   - bool: false when the buffer does not start with the magic and the whole header of a page.
func ParseOggPage(buf []byte) (OggPage, bool) {
	page := OggPage{Lacing: nil, Body: nil, Length: 0, Serial: 0, Version: 0, Flags: 0}

	if len(buf) < oggPageHeaderSize || !has(buf, 0, OggMagic) {
		return page, false
	}

	page.Serial = binary.LittleEndian.Uint32(buf[oggSerialAt:])
	page.Version, page.Flags = buf[oggVersionAt], buf[oggFlagsAt]

	bodyAt := oggPageHeaderSize + int(buf[oggSegmentsAt])
	if len(buf) < bodyAt {
		return page, true
	}

	page.Lacing, page.Length = buf[oggPageHeaderSize:bodyAt], bodyAt

	for _, lacing := range page.Lacing {
		page.Length += int(lacing)
	}

	page.Body = buf[bodyAt:min(len(buf), page.Length)]

	return page, true
}

// ReadOggPage reads the next page of an Ogg stream whole.
//
// Parameters:
//   - src: the stream, from the page's start.
//
// Returns:
//   - OggPage: the page.
//   - error: [io.EOF] at the stream's end, [ErrUnrecognized] for something other than a page, or the read
//     failure.
func ReadOggPage(src io.Reader) (OggPage, error) {
	head := make([]byte, oggPageHeaderSize, oggPageHeaderSize+oggMaxSegments)

	_, err := io.ReadFull(src, head)
	if errors.Is(err, io.EOF) {
		return OggPage{}, io.EOF
	}

	if err != nil {
		return OggPage{}, fmt.Errorf("read Ogg page: %w", err)
	}

	if !has(head, 0, OggMagic) {
		return OggPage{}, fmt.Errorf("%w: not an Ogg page", ErrUnrecognized)
	}

	head = head[:oggPageHeaderSize+int(head[oggSegmentsAt])]

	err = readRest(src, head[oggPageHeaderSize:])
	if err != nil {
		return OggPage{}, err
	}

	page, _ := ParseOggPage(head)

	page.Body = make([]byte, page.Length-len(head)) //nolint:makezero // Filled by io.ReadFull, not append.

	err = readRest(src, page.Body)
	if err != nil {
		return OggPage{}, err
	}

	return page, nil
}

// readRest fills buf with more of a page. The stream cannot end there.
//
// Parameters:
//   - src: the stream.
//   - buf: the buffer to fill.
//
// Returns:
//   - error: [io.ErrUnexpectedEOF] for a page cut short, or the read failure.
func readRest(src io.Reader, buf []byte) error {
	_, err := io.ReadFull(src, buf)
	if errors.Is(err, io.EOF) {
		err = io.ErrUnexpectedEOF
	}

	if err != nil {
		return fmt.Errorf("read Ogg page: %w", err)
	}

	return nil
}

// OggCodec names the codec whose identification header starts packet. That is the first packet of
// an Ogg logical stream.
//
// Parameters:
//   - packet: the start of the packet.
//
// Returns:
//   - audio.Codec: [audio.CodecVorbis], [audio.CodecOpus], [audio.CodecOggFLAC], or
//     [audio.CodecUnknown] for another codec.
func OggCodec(packet []byte) audio.Codec {
	switch {
	case has(packet, 0, vorbisMagic):
		return audio.CodecVorbis
	case has(packet, 0, opusMagic):
		return audio.CodecOpus
	case has(packet, 0, oggFLACMagic):
		return audio.CodecOggFLAC
	default:
		return audio.CodecUnknown
	}
}

// Sniff names the codec of a FLAC or Ogg file from its start.
//
// Parameters:
//   - head: the first [SniffSize] bytes of the file, or a shorter file whole.
//
// Returns:
//   - audio.Codec: [audio.CodecFLAC], a codec [OggCodec] names, or [audio.CodecUnknown] for any other
//     file.
func Sniff(head []byte) audio.Codec {
	if has(head, 0, flacMagic) {
		return audio.CodecFLAC
	}

	page, ok := ParseOggPage(head)
	if !ok {
		return audio.CodecUnknown
	}

	return OggCodec(page.FirstPacket())
}

// BeginsStream reports whether the page is the first of its logical stream.
//
// Returns:
//   - bool: whether the page begins a logical stream.
func (p *OggPage) BeginsStream() bool {
	return p.Flags&oggBeginsStream != 0
}

// ContinuesPacket reports whether the page starts with the rest of the packet before it.
//
// Returns:
//   - bool: whether the page continues a packet.
func (p *OggPage) ContinuesPacket() bool {
	return p.Flags&oggContinuesPacket != 0
}

// FirstPacket returns the packet in the page's first segments, up to and including the first
// segment shorter than 255 bytes and cut to the bytes read. On the first page of a logical stream,
// it is the codec's identification header.
//
// Returns:
//   - []byte: the packet, or as much of it as was read.
func (p *OggPage) FirstPacket() []byte {
	length := 0

	for segment, ends := range p.Segments() {
		length += len(segment)

		if ends {
			break
		}
	}

	return p.Body[:length]
}

// Segments yields the segments of the page's body in order, as far as the bytes read hold them,
// each with whether it ends its packet. A packet continues past a segment of 255 bytes, onto the
// next segment or the next page.
//
// Returns:
//   - [iter.Seq2][[]byte, bool]: the segments, each with whether it ends its packet.
func (p *OggPage) Segments() iter.Seq2[[]byte, bool] {
	return func(yield func([]byte, bool) bool) {
		body := p.Body

		for _, lacing := range p.Lacing {
			size := min(int(lacing), len(body))

			if !yield(body[:size], lacing < oggLastLacing) || size < int(lacing) {
				return
			}

			body = body[size:]
		}
	}
}

// Whole reports whether the bytes read included the whole page.
//
// Returns:
//   - bool: whether the page's body is all there.
func (p *OggPage) Whole() bool {
	return p.Lacing != nil && oggPageHeaderSize+len(p.Lacing)+len(p.Body) == p.Length
}

// ogg reads the identification header in the first page of an Ogg stream.
//
// Parameters:
//   - off: the offset of the first page.
//
// Returns:
//   - Info: the codec and sample rate, with the input rate of Opus or the bit depth and length of
//     FLAC.
//   - error: [ErrUnrecognized] for a codec other than Vorbis, Opus, or FLAC, or the read failure.
func (s *source) ogg(off int64) (Info, error) {
	head, err := s.readUpTo(off, oggPageHeaderSize+oggMaxSegments+identSize)
	if err != nil {
		return Info{}, err
	}

	page, ok := ParseOggPage(head)
	if !ok || page.Lacing == nil {
		return Info{}, fmt.Errorf("%w: file ends inside its header", ErrUnrecognized)
	}

	if page.Version != 0 {
		return Info{}, fmt.Errorf("%w: Ogg page version %d", ErrUnrecognized, page.Version)
	}

	packet := page.FirstPacket()

	switch OggCodec(packet) {
	case audio.CodecVorbis:
		return vorbisIdent(packet)
	case audio.CodecOpus:
		return opusHead(packet)
	case audio.CodecOggFLAC:
		return flacInfo(packet[min(len(packet), oggFLACMappingSize):])
	default:
		return Info{}, fmt.Errorf("%w: Ogg stream is not Vorbis, Opus, or FLAC", ErrUnrecognized)
	}
}

// vorbisIdent reads a Vorbis identification header.
//
// Parameters:
//   - packet: the start of the header.
//
// Returns:
//   - Info: the codec and sample rate, without a bit depth, which Vorbis has not.
//   - error: [ErrUnrecognized].
func vorbisIdent(packet []byte) (Info, error) {
	if len(packet) < vorbisSize || binary.LittleEndian.Uint32(packet[vorbisVersionAt:]) != 0 {
		return Info{}, fmt.Errorf("%w: invalid Vorbis identification header", ErrUnrecognized)
	}

	rate := binary.LittleEndian.Uint32(packet[vorbisRateAt:])
	if rate == 0 {
		return Info{}, fmt.Errorf("%w: Vorbis stream has no sample rate", ErrUnrecognized)
	}

	return Info{Codec: codecVorbis, BitDepth: 0, SampleRate: int(rate), InputRate: 0, Samples: 0}, nil
}

// opusHead reads an Opus identification header. Opus decodes to 48 kHz whatever its input was, so
// that is the sample rate. The input rate is only a note of what was encoded, and an implausible
// one is dropped.
//
// Parameters:
//   - packet: the start of the header.
//
// Returns:
//   - Info: the codec, the 48 kHz sample rate, and the input rate when the header gives one.
//   - error: [ErrUnrecognized] for a short header or a major version other than 0.
func opusHead(packet []byte) (Info, error) {
	if len(packet) < opusSize || packet[opusVersionAt]>>opusMajorShift != 0 {
		return Info{}, fmt.Errorf("%w: invalid Opus identification header", ErrUnrecognized)
	}

	input := int(binary.LittleEndian.Uint32(packet[opusInputRateAt:]))
	if input < 0 || input > maxSampleRate {
		input = 0
	}

	return Info{Codec: codecOpus, BitDepth: 0, SampleRate: opusRate, InputRate: input, Samples: 0}, nil
}
