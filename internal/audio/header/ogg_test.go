// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package header

import (
	"bytes"
	"encoding/binary"
	"io"
	"slices"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// oggPage returns a first Ogg page with a stream structure version and one packet.
//
// Parameters:
//   - version: the stream structure version.
//   - packet: the packet.
//
// Returns:
//   - []byte: the page.
func oggPage(version byte, packet []byte) []byte {
	page := append([]byte(OggMagic), version, 0x02)
	page = append(page, make([]byte, oggSegmentsAt-len(page))...)

	var table []byte

	rest := len(packet)
	for ; rest >= oggLastLacing; rest -= oggLastLacing {
		table = append(table, oggLastLacing)
	}

	table = append(table, byte(rest))
	page = append(page, byte(len(table)))
	page = append(page, table...)

	return append(page, packet...)
}

// vorbisPacket returns a Vorbis identification header with version and rate.
//
// Parameters:
//   - version: the Vorbis version.
//   - rate: the sample rate in Hz.
//
// Returns:
//   - []byte: the packet.
func vorbisPacket(version, rate uint32) []byte {
	packet := binary.LittleEndian.AppendUint32([]byte(vorbisMagic), version)
	packet = append(packet, 2)
	packet = binary.LittleEndian.AppendUint32(packet, rate)

	return append(packet, make([]byte, 14)...)
}

// opusPacket returns an Opus identification header with version and input rate.
//
// Parameters:
//   - version: the Opus version.
//   - input: the input sample rate in Hz.
//
// Returns:
//   - []byte: the packet.
func opusPacket(version byte, input uint32) []byte {
	packet := append([]byte(opusMagic), version, 2, 0x38, 0x01)
	packet = binary.LittleEndian.AppendUint32(packet, input)

	return append(packet, 0, 0, 0)
}

// TestOgg covers reading the identification header of the first Ogg page:
//   - Vorbis.
//   - Opus encoded from 44.1 kHz audio.
//   - Opus without an input rate.
//   - an Opus input rate no audio has.
//   - a first packet longer than one segment.
func TestOgg(t *testing.T) {
	t.Parallel()

	long := append(vorbisPacket(0, 32_000), make([]byte, 300)...)

	// tests lists each first packet and the format it declares.
	tests := []struct {
		// name names the case.
		name string
		// packet is the first packet.
		packet []byte
		// want is the format.
		want Info
	}{
		{name: "vorbis", packet: vorbisPacket(0, 44_100), want: Info{Codec: "VORBIS", SampleRate: 44_100}},
		{
			name: "opus", packet: opusPacket(1, 44_100),
			want: Info{Codec: "OPUS", SampleRate: 48_000, InputRate: 44_100},
		},
		{name: "opus without input rate", packet: opusPacket(1, 0), want: Info{Codec: "OPUS", SampleRate: 48_000}},
		{
			name: "opus implausible input rate", packet: opusPacket(1, 0xffffffff),
			want: Info{Codec: "OPUS", SampleRate: 48_000},
		},
		{name: "long packet", packet: long, want: Info{Codec: "VORBIS", SampleRate: 32_000}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			info, err := probeBytes(t, oggPage(0, tt.packet))
			require.NoError(t, err)
			assert.Equal(t, tt.want, info)
		})
	}
}

// TestOggUnrecognized covers Ogg streams the probe cannot read:
//   - a page version other than 0.
//   - a codec other than Vorbis, Opus, or FLAC.
//   - a FLAC mapping header cut short.
//   - a Vorbis header with a version other than 0 or no sample rate.
//   - a short Vorbis or Opus header.
//   - an Opus major version other than 0.
//   - a page cut off inside its segment table.
func TestOggUnrecognized(t *testing.T) {
	t.Parallel()

	page := oggPage(0, vorbisPacket(0, 44_100))

	// tests maps each case to its file.
	tests := map[string][]byte{
		"page version":   oggPage(1, vorbisPacket(0, 44_100)),
		"speex":          oggPage(0, []byte("Speex   1.2\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00")),
		"short flac":     oggPage(0, []byte("\x7fFLAC\x01\x00\x00\x01fLaC\x00\x00\x00\x22")),
		"vorbis version": oggPage(0, vorbisPacket(1, 44_100)),
		"vorbis rate":    oggPage(0, vorbisPacket(0, 0)),
		"short vorbis":   oggPage(0, vorbisPacket(0, 44_100)[:12]),
		"short opus":     oggPage(0, opusPacket(1, 48_000)[:16]),
		"opus version":   oggPage(0, opusPacket(0x10, 48_000)),
		"cut off":        page[:oggPageHeaderSize],
	}

	for name, file := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := probeBytes(t, file)
			require.ErrorIs(t, err, ErrUnrecognized)
		})
	}
}

// TestParseOggPage covers reading an Ogg page as far as its bytes go. The cases are a whole page,
// one cut inside its body, one cut inside its segment table, and bytes that do not start with a
// page header.
func TestParseOggPage(t *testing.T) {
	t.Parallel()

	long := make([]byte, 300)
	long[0] = 1
	whole := oggPage(0, long)

	page, ok := ParseOggPage(whole)
	require.True(t, ok)
	assert.True(t, page.Whole())
	assert.True(t, page.BeginsStream())
	assert.Equal(t, len(whole), page.Length)
	assert.Equal(t, []byte{255, 45}, page.Lacing)
	assert.Equal(t, long, page.FirstPacket(), "a packet runs past a segment of 255 bytes")

	ends := []bool{}
	for _, end := range page.Segments() {
		ends = append(ends, end)
	}

	assert.Equal(t, []bool{false, true}, ends)

	cut, ok := ParseOggPage(whole[:100])
	require.True(t, ok)
	assert.False(t, cut.Whole())
	assert.Equal(t, len(whole), cut.Length)
	assert.Equal(t, long[:100-oggPageHeaderSize-2], cut.FirstPacket())

	table, ok := ParseOggPage(whole[:oggPageHeaderSize+1])
	require.True(t, ok)
	assert.Nil(t, table.Lacing)
	assert.Empty(t, table.FirstPacket())
	assert.False(t, table.Whole())

	_, ok = ParseOggPage(whole[:oggPageHeaderSize-1])
	assert.False(t, ok, "a short header")

	_, ok = ParseOggPage(append([]byte("ID3"), whole...))
	assert.False(t, ok, "no magic")
}

// TestOggCodec covers naming the codec from a first packet of Vorbis, Opus, FLAC in Ogg, or a codec
// gofi does not name.
func TestOggCodec(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		packet []byte
		want   audio.Codec
	}{
		"vorbis":  {packet: vorbisPacket(0, 44_100), want: audio.CodecVorbis},
		"opus":    {packet: opusPacket(1, 48_000), want: audio.CodecOpus},
		"flac":    {packet: []byte("\x7fFLAC\x01\x00"), want: audio.CodecOggFLAC},
		"speex":   {packet: []byte("Speex   1.2"), want: audio.CodecUnknown},
		"nothing": {packet: nil, want: audio.CodecUnknown},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, OggCodec(tt.packet))
		})
	}
}

// TestSniff covers naming the codec of a FLAC file, of FLAC, Vorbis, and Opus in Ogg, and of files that
// are neither.
func TestSniff(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]audio.Codec{
		"s16-44k-stereo.flac": audio.CodecFLAC, "flac-44k.oga": audio.CodecOggFLAC,
		"vorbis-44k.ogg": audio.CodecVorbis, "opus-44k.opus": audio.CodecOpus,
		"vbr-art.mp3": audio.CodecUnknown, "not-audio.mp3": audio.CodecUnknown,
	} {
		data := fixture(t, name)
		assert.Equal(t, want, Sniff(data[:min(len(data), SniffSize)]), name)
	}

	assert.Equal(t, audio.CodecUnknown, Sniff(nil))
}

// TestReadOggPage covers reading the pages of a stream one after another. The readers it covers give the
// bytes whole, one at a time, and with their end.
func TestReadOggPage(t *testing.T) {
	t.Parallel()

	first := oggPage(0, vorbisPacket(0, 44_100))
	second := oggPage(0, make([]byte, 300))
	second[oggFlagsAt] = oggContinuesPacket
	stream := slices.Concat(first, second)

	for name, src := range map[string]io.Reader{
		"whole":     bytes.NewReader(stream),
		"one byte":  iotest.OneByteReader(bytes.NewReader(stream)),
		"early end": iotest.DataErrReader(bytes.NewReader(stream)),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			for at, whole := range [][]byte{first, second} {
				want, ok := ParseOggPage(whole)
				require.True(t, ok)

				page, err := ReadOggPage(src)
				require.NoError(t, err)
				assert.Equal(t, want, page)
				assert.True(t, page.Whole())
				assert.Equal(t, at == 1, page.ContinuesPacket())
			}

			_, err := ReadOggPage(src)
			assert.Equal(t, io.EOF, err)
		})
	}
}

// TestReadOggPageFails covers something other than a page, a page cut short in each of its parts, and a read
// that fails in each.
func TestReadOggPageFails(t *testing.T) {
	t.Parallel()

	page := oggPage(0, make([]byte, 300))

	_, err := ReadOggPage(bytes.NewReader(append([]byte("ID3"), page...)))
	require.ErrorIs(t, err, ErrUnrecognized)

	for _, at := range []int{10, oggPageHeaderSize, oggPageHeaderSize + 1, oggPageHeaderSize + 2, 100} {
		_, err = ReadOggPage(bytes.NewReader(page[:at]))
		require.ErrorIs(t, err, io.ErrUnexpectedEOF, "cut at %d", at)

		_, err = ReadOggPage(io.MultiReader(bytes.NewReader(page[:at]), iotest.ErrReader(io.ErrClosedPipe)))
		require.ErrorIs(t, err, io.ErrClosedPipe, "failed at %d", at)
	}
}
