// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package decode

import (
	"bytes"
	"encoding/binary"
	"io"
	"math/bits"
	"os"
	"path/filepath"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/header"
)

// bitWriter writes bits least significant first, as a Vorbis setup header holds them.
type bitWriter struct {
	// data holds the bytes written.
	data []byte
	// at is the next bit.
	at int
}

// write writes the n low bits of value.
//
// Parameters:
//   - value: the bits.
//   - n: how many.
func (w *bitWriter) write(value uint64, n int) {
	for i := range n {
		if w.at%8 == 0 {
			w.data = append(w.data, 0)
		}

		w.data[w.at/8] |= byte(value>>i&1) << (w.at % 8)
		w.at++
	}
}

// codebook is what a crafted codebook says.
type codebook struct {
	// dimensions is the codebook's dimensions.
	dimensions uint64
	// entries is its entries.
	entries uint64
	// lookup is its lookup type.
	lookup uint64
	// ordered reports whether its lengths come in one run of every entry.
	ordered bool
	// stalls reports whether its ordered runs hold no entries, past the longest code.
	stalls bool
}

// setupPacket returns a setup header with a codebook, its lengths and lookup values all
// present, unless trim cuts bytes off its end.
//
// Parameters:
//   - book: the codebook.
//   - trim: how many bytes to cut off.
//
// Returns:
//   - []byte: the header.
func setupPacket(book codebook, trim int) []byte {
	w := &bitWriter{data: nil, at: 0}
	w.write(0, bookCountBits)
	w.write(vorbisBookSync, bookSyncBits)
	w.write(book.dimensions, bookDimensionBits)
	w.write(book.entries, bookEntryBits)

	switch {
	case book.stalls:
		w.write(1, 1)
		w.write(0, bookLengthBits)

		for range vorbisMaxCodeLength + 1 {
			w.write(0, bits.Len64(book.entries))
		}
	case book.ordered:
		w.write(1, 1)
		w.write(0, bookLengthBits)
		w.write(book.entries, bits.Len64(book.entries))
	default:
		w.write(0, 2)

		for range book.entries {
			w.write(4, bookLengthBits)
		}
	}

	w.write(book.lookup, bookLookupBits)

	if book.lookup != 0 {
		w.write(0, 2*bookFloatBits)
		w.write(0, bookValueSizeBits)
		w.write(0, 1)

		for range book.entries * book.dimensions {
			w.write(0, 1)
		}
	}

	packet := append([]byte(vorbisSetupMagic), w.data...)

	return packet[:len(packet)-trim]
}

// oggPage returns an Ogg page of whole packets of a logical stream, with the checksum the
// decoder verifies.
//
// Parameters:
//   - serial: the logical stream.
//   - begins: whether the page starts the stream.
//   - packets: the packets.
//
// Returns:
//   - []byte: the page.
func oggPage(serial uint32, begins bool, packets ...[]byte) []byte {
	var table, body []byte

	for _, packet := range packets {
		left := len(packet)
		for left >= oggLacingMax {
			table = append(table, oggLacingMax)
			left -= oggLacingMax
		}

		table = append(table, byte(left))
		body = append(body, packet...)
	}

	head := make([]byte, oggPageHeader, oggPageHeader+len(table)+len(body))
	copy(head, header.OggMagic)

	if begins {
		head[oggHeaderTypeAt] = oggBeginsStream
	}

	binary.LittleEndian.PutUint32(head[oggSerialAt:], serial)
	head[oggSegmentsAt] = byte(len(table))

	page := append(append(head, table...), body...)
	binary.LittleEndian.PutUint32(page[oggChecksumAt:], oggChecksum(page))

	return page
}

// The Ogg page layout the test pages are built to, after RFC 3533.
const (
	// oggPageHeader is the size of a page header before its segment table.
	oggPageHeader = 27
	// oggHeaderTypeAt is the offset of the page's flags.
	oggHeaderTypeAt = 5
	// oggBeginsStream flags the first page of a logical stream.
	oggBeginsStream = 0x02
	// oggSerialAt is the offset of the logical stream's serial number.
	oggSerialAt = 14
	// oggChecksumAt is the offset of an Ogg page's checksum.
	oggChecksumAt = 22
	// oggSegmentsAt is the offset of the number of entries in the segment table.
	oggSegmentsAt = 26
	// oggLacingMax is the lacing value of a segment that a packet continues past.
	oggLacingMax = 255
	// vorbisIdentMagic starts a Vorbis identification header.
	vorbisIdentMagic = "\x01vorbis"
)

// oggChecksum returns an Ogg page's CRC-32: polynomial 0x04c11db7, unreflected, over the page
// with its checksum field zero.
//
// Parameters:
//   - page: the page, whose checksum field is zero.
//
// Returns:
//   - uint32: the checksum.
func oggChecksum(page []byte) uint32 {
	var crc uint32

	for _, b := range page {
		crc ^= uint32(b) << 24

		for range 8 {
			if crc&0x80000000 != 0 {
				crc = crc<<1 ^ 0x04c11db7
			} else {
				crc <<= 1
			}
		}
	}

	return crc
}

// vorbisStream returns the pages of a logical Vorbis stream's headers, with a setup header: an
// identification header for 44.1 kHz stereo and an empty comment header.
//
// Parameters:
//   - serial: the logical stream.
//   - setup: the setup header.
//
// Returns:
//   - []byte: the pages.
func vorbisStream(serial uint32, setup []byte) []byte {
	ident := make([]byte, 30)
	copy(ident, vorbisIdentMagic)
	ident[11] = 2
	binary.LittleEndian.PutUint32(ident[12:], 44_100)
	ident[28], ident[29] = 0xb8, 1

	comment := append([]byte("\x03vorbis"), make([]byte, 8)...)
	comment = append(comment, 1)

	return append(oggPage(serial, true, ident), oggPage(serial, false, comment, setup)...)
}

// fixtureOgg returns the Vorbis fixture's bytes.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - []byte: the file.
func fixtureOgg(t *testing.T) []byte {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("..", "testdata", "vorbis-44k.ogg"))
	require.NoError(t, err)

	return data
}

// TestCheckOggPasses covers a Vorbis file an encoder wrote. Its setup header's codebooks pass. A
// file comes back from its start, and a stream comes back with every byte.
func TestCheckOggPasses(t *testing.T) {
	t.Parallel()

	data := fixtureOgg(t)

	checked, err := checkOgg(fileBody{Reader: bytes.NewReader(data)})
	require.NoError(t, err)

	read, err := io.ReadAll(checked)
	require.NoError(t, err)
	assert.Equal(t, data, read)

	checked, err = checkOgg(streamBody{Reader: bytes.NewReader(data)})
	require.NoError(t, err)
	require.NoError(t, iotest.TestReader(checked, data))

	stream := newCheckedOgg(bytes.NewReader(data))
	_, err = io.Copy(io.Discard, stream)
	require.NoError(t, err)
	assert.True(t, stream.firstChecked(), "the fixture's setup header was walked")
}

// TestCheckVorbisSetup covers the codebooks the decoder would read unsafely, beside two it reads
// safely. The unsafe ones are:
//   - a codebook with no entries.
//   - a lookup table larger than the header holds or past any encoder's.
//   - a lookup with no dimensions.
//   - ordered runs that pass the longest code before they reach the entries.
//   - a header cut short.
func TestCheckVorbisSetup(t *testing.T) {
	t.Parallel()

	require.NoError(t, checkVorbisSetup(setupPacket(codebook{dimensions: 2, entries: 16, lookup: 2, ordered: false, stalls: false}, 0)))
	require.NoError(t, checkVorbisSetup(setupPacket(codebook{dimensions: 1, entries: 8, lookup: 0, ordered: true, stalls: false}, 0)))

	for name, tc := range map[string]struct {
		packet []byte
		want   error
	}{
		"no entries":      {setupPacket(codebook{dimensions: 1, entries: 0, lookup: 0, ordered: false, stalls: false}, 0), errBookEmpty},
		"no dimensions":   {setupPacket(codebook{dimensions: 0, entries: 4, lookup: 2, ordered: false, stalls: false}, 0), errBookLookup},
		"values too many": {setupPacket(codebook{dimensions: 65535, entries: 1 << 9, lookup: 2, ordered: true, stalls: false}, 1<<20), errBookLookup},
		"cut short":       {setupPacket(codebook{dimensions: 2, entries: 16, lookup: 2, ordered: false, stalls: false}, 2), errBookEnds},
		"runs stall":      {setupPacket(codebook{dimensions: 1, entries: 1 << 20, lookup: 0, ordered: true, stalls: true}, 0), errBookLengths},
		"not setup":       {[]byte("\x03vorbis"), errBadOgg},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := checkVorbisSetup(tc.packet)
			require.ErrorIs(t, err, errBadOgg)

			if tc.want != nil {
				require.ErrorIs(t, err, tc.want)
			}
		})
	}
}

// TestCheckOggChained covers a stream that chains a logical stream with an unsafe setup header
// after a good one, as a station's next track would. The good stream's bytes pass. The read then
// fails rather than handing the decoder the unsafe header. Bytes between pages pass as they are.
func TestCheckOggChained(t *testing.T) {
	t.Parallel()

	good := vorbisStream(1, setupPacket(codebook{dimensions: 2, entries: 16, lookup: 2, ordered: false, stalls: false}, 0))
	bad := vorbisStream(2, setupPacket(codebook{dimensions: 1, entries: 0, lookup: 0, ordered: false, stalls: false}, 0))
	junk := []byte("junk")

	read, err := io.ReadAll(newCheckedOgg(bytes.NewReader(append(append(append([]byte{}, junk...), good...), bad...))))
	require.ErrorIs(t, err, errBadOgg)
	require.ErrorIs(t, err, errBookEmpty)
	assert.True(t, bytes.HasPrefix(read, append(append([]byte{}, junk...), good...)), "what came before passed")
	assert.Less(t, len(read), len(junk)+len(good)+len(bad))
}

// TestDecodeMalformedVorbis covers a Vorbis stream with an unsafe setup header failing to decode,
// rather than the decoder building a code table of four billion entries.
func TestDecodeMalformedVorbis(t *testing.T) {
	t.Parallel()

	stream := vorbisStream(1, setupPacket(codebook{dimensions: 1, entries: 0, lookup: 0, ordered: false, stalls: false}, 0))

	_, err := Decode(t.Context(), streamBody{Reader: bytes.NewReader(stream)}, audio.CodecOgg)
	require.ErrorIs(t, err, errBadOgg)
}

// TestCheckOggManyTracks covers a station's stream over many tracks, each a logical stream of
// its own. Every one is checked, however many there are, since a stream is forgotten once its
// headers are through.
func TestCheckOggManyTracks(t *testing.T) {
	t.Parallel()

	setup := setupPacket(codebook{dimensions: 2, entries: 16, lookup: 2, ordered: false, stalls: false}, 0)

	stream := make([]byte, 0, 2*oggMaxStreams*len(vorbisStream(1, setup)))
	for track := range uint32(2 * oggMaxStreams) {
		stream = append(stream, vorbisStream(track+1, setup)...)
	}

	read, err := io.ReadAll(newCheckedOgg(bytes.NewReader(stream)))
	require.NoError(t, err)
	assert.Equal(t, stream, read)
}
