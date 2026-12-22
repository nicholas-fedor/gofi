// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package check

import (
	"bytes"
	"fmt"
	"math"
	"math/bits"
)

// setupBits reads a Vorbis setup header's bits, least significant first. The decoder reads zeros
// past the end, and this says when the bits run out.
type setupBits struct {
	// data is the header after its packet type and "vorbis".
	data []byte
	// at is the next bit.
	at uint64
}

// Limits of a Vorbis setup header that the Vorbis decoder sizes its tables by.
const (
	// vorbisSetupMagic starts a Vorbis setup header, with the packet type and then "vorbis".
	vorbisSetupMagic = "\x05vorbis"
	// vorbisBookSync starts each codebook.
	vorbisBookSync = 0x564342
	// vorbisMaxCodeLength is the longest code a codebook may give an entry.
	vorbisMaxCodeLength = 32
	// vorbisBookValues is the most values one codebook's lookup table may hold, far past any
	// encoder's.
	vorbisBookValues = 1 << 24
	// vorbisBooksBudget is the most memory every codebook's tables may take together.
	vorbisBooksBudget = 256 << 20
	// vorbisCodeBytes is the memory the decoder's code table takes for each entry, which is two
	// uint32 nodes and a byte of length.
	vorbisCodeBytes = 9
	// vorbisValueBytes is the memory of one lookup value or multiplicand.
	vorbisValueBytes = 4
	// bitsPerByte is how many bits a byte holds.
	bitsPerByte = 8
)

// The widths of a codebook header's fields, in bits.
const (
	bookSyncBits      = 24
	bookDimensionBits = 16
	bookEntryBits     = 24
	bookLengthBits    = 5
	bookLookupBits    = 4
	bookFloatBits     = 32
	bookValueSizeBits = 4
	bookCountBits     = 8
	bookLookupScalar  = 1
	bookLookupVector  = 2
	bookFloats        = 2
)

// checkVorbisSetup walks the codebooks of a Vorbis setup header, which the decoder sizes its tables
// by before it checks anything.
//
// A codebook with no entries underflows the decoder's code table. An ordered codebook whose counts
// never reach its entries loops it forever. A lookup table has a value for each dimension of each
// entry, so it can ask for terabytes. Each of these is refused, as is a header whose bits run out
// before its codebooks end.
//
// Parameters:
//   - packet: the setup header.
//
// Returns:
//   - error: the malformed header failure of a header the decoder would read unsafely.
func checkVorbisSetup(packet []byte) error {
	if !bytes.HasPrefix(packet, []byte(vorbisSetupMagic)) {
		return fmt.Errorf("%w: the third Vorbis header is not the setup header", errBadOgg)
	}

	in := &setupBits{data: packet[len(vorbisSetupMagic):], at: 0}

	count, ok := in.read(bookCountBits)
	if !ok {
		return fmt.Errorf("%w: the setup header ends before its codebooks", errBadOgg)
	}

	budget := uint64(vorbisBooksBudget)

	for book := range count + 1 {
		cost, err := checkCodebook(in)
		if err != nil {
			return fmt.Errorf("%w: codebook %d: %w", errBadOgg, book, err)
		}

		if cost > budget {
			return fmt.Errorf("%w: the codebooks take more than %d MiB", errBadOgg, vorbisBooksBudget/mebibyte)
		}

		budget -= cost
	}

	return nil
}

// checkCodebook reads one codebook as the decoder does, without building it.
//
// Parameters:
//   - in: the header's bits, at the codebook.
//
// Returns:
//   - uint64: the memory the decoder takes for the codebook.
//   - error: what makes it unsafe.
func checkCodebook(in *setupBits) (uint64, error) {
	dimensions, entries, err := in.bookCodes()
	if err != nil {
		return 0, err
	}

	cost := entries * vorbisCodeBytes

	lookup, ok := in.read(bookLookupBits)

	switch {
	case !ok:
		return 0, errBookEnds
	case lookup == 0:
		return cost, nil
	default:
		values, err := in.bookLookup(lookup, entries, dimensions)

		return cost + values, err
	}
}

// bookCodes reads a codebook's header and its code lengths.
//
// Returns:
//   - dimensions: the codebook's dimensions.
//   - entries: its entries.
//   - err: what makes it unsafe.
//
//nolint:nonamedreturns // Same-type returns need names.
func (b *setupBits) bookCodes() (dimensions, entries uint64, err error) {
	if sync, ok := b.read(bookSyncBits); !ok || sync != vorbisBookSync {
		return 0, 0, errBookSync
	}

	dims, _ := b.read(bookDimensionBits)
	count, _ := b.read(bookEntryBits)
	ordered, ok := b.read(1)

	switch {
	case !ok:
		return 0, 0, errBookEnds
	case count == 0:
		return 0, 0, errBookEmpty
	case ordered == 1:
		ok = b.orderedLengths(uint64(count))
	default:
		ok = b.lengths(uint64(count))
	}

	if !ok {
		return 0, 0, errBookLengths
	}

	return uint64(dims), uint64(count), nil
}

// bookLookup reads a codebook's lookup table, whose values the decoder builds whatever their count.
//
// Parameters:
//   - lookup: the lookup type.
//   - entries: the codebook's entries.
//   - dimensions: its dimensions.
//
// Returns:
//   - uint64: the memory the decoder takes for the table.
//   - error: what makes it unsafe.
func (b *setupBits) bookLookup(lookup uint32, entries, dimensions uint64) (uint64, error) {
	if lookup > bookLookupVector || dimensions == 0 {
		return 0, errBookLookup
	}

	values := entries * dimensions
	if values > vorbisBookValues {
		return 0, fmt.Errorf("%w: %d values", errBookLookup, values)
	}

	b.skip(bookFloatBits * bookFloats)

	size, _ := b.read(bookValueSizeBits)
	_, ok := b.read(1)

	multiplicands := values
	if lookup == bookLookupScalar {
		multiplicands = uint64(math.Floor(math.Pow(float64(entries), 1/float64(dimensions))))
	}

	if !ok || !b.skip(multiplicands*uint64(size+1)) {
		return 0, errBookEnds
	}

	return (values + multiplicands) * vorbisValueBytes, nil
}

// lengths reads the code lengths of an unordered codebook. It reads every entry's, or only the used
// entries' for a sparse one.
//
// Parameters:
//   - entries: the codebook's entries.
//
// Returns:
//   - bool: whether the header holds them.
func (b *setupBits) lengths(entries uint64) bool {
	sparse, ok := b.read(1)

	for i := uint64(0); ok && i < entries; i++ {
		used := uint32(1)
		if sparse == 1 {
			used, ok = b.read(1)
		}

		if ok && used == 1 {
			_, ok = b.read(bookLengthBits)
		}
	}

	return ok
}

// orderedLengths reads the code lengths of an ordered codebook. They come as runs of entries, each
// one code length longer than the last. The runs must add up to the codebook's entries within the
// longest code.
//
// Parameters:
//   - entries: the codebook's entries.
//
// Returns:
//   - bool: whether the runs add up to the entries in codes of up to 32 bits.
func (b *setupBits) orderedLengths(entries uint64) bool {
	length, ok := b.read(bookLengthBits)
	length++

	for at := uint64(0); ok && at < entries; length++ {
		if length > vorbisMaxCodeLength {
			return false
		}

		var run uint32

		run, ok = b.read(uint(bits.Len64(entries - at)))
		if uint64(run) > entries-at {
			return false
		}

		at += uint64(run)
	}

	return ok
}

// read reads up to 32 bits, least significant first.
//
// Parameters:
//   - count: how many bits.
//
// Returns:
//   - uint32: the bits.
//   - bool: false when the header ends first.
func (b *setupBits) read(count uint) (uint32, bool) {
	if b.at+uint64(count) > b.size() {
		b.at = b.size()

		return 0, false
	}

	var value uint32

	for i := range count {
		bit := b.at + uint64(i)

		value |= uint32(b.data[bit/bitsPerByte]>>(bit%bitsPerByte)&1) << i
	}

	b.at += uint64(count)

	return value, true
}

// size returns how many bits the header holds.
//
// Returns:
//   - uint64: the bits.
func (b *setupBits) size() uint64 {
	return uint64(len(b.data)) * bitsPerByte
}

// skip moves past bits.
//
// Parameters:
//   - count: how many bits.
//
// Returns:
//   - bool: false when the header ends first.
func (b *setupBits) skip(count uint64) bool {
	if count > b.size()-b.at {
		b.at = b.size()

		return false
	}

	b.at += count

	return true
}
