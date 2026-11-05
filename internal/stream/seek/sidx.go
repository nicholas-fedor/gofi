// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package seek

import (
	"encoding/binary"
	"time"
)

// mp4Index is what the start of a fragmented MP4 file says about where to start it partway
// through. YouTube's M4A audio is such a file. The index holds the header up to the end of the
// moov box and the fragments the sidx box lists.
type mp4Index struct {
	// frags are the fragments' start times and bytes, in order.
	frags []cuePoint
	// header is where the moov box ends, so the bytes before it are the header.
	header int
}

// sidxHead is the part of a sidx box before its references.
type sidxHead struct {
	// scale is the ticks in a second.
	scale int
	// start is when the first fragment starts, in ticks.
	start int
	// offset is how far after the box the first fragment starts.
	offset int
	// count is how many references follow.
	count int
	// refs is where the references start in the box's body.
	refs int
}

// The MP4 boxes and fields gofi reads.
const (
	// boxHeader is the length of a box's size and type.
	boxHeader = 8
	// largeSize is the length of the 64-bit size that follows a box size of 1.
	largeSize = 8
	// sidxRef is the length of one sidx reference.
	sidxRef = 12
	// sidxFixed is the length of a version 0 sidx before its references: version and flags,
	// reference ID, timescale, two 32-bit times, reserved and reference count.
	sidxFixed = 24
	// sidxWide is the length of each of a version 1 sidx's two times, and how much longer its
	// fixed part is.
	sidxWide = 8
	// sidxNarrow is the length of each of a version 0 sidx's two times.
	sidxNarrow = 4
	// sidxScale is where a sidx's timescale starts, after its version, flags and reference ID.
	sidxScale = 8
	// sidxTimes is where its earliest time and first offset start.
	sidxTimes = 12
	// refSizeMask keeps a reference's size, without its type bit.
	refSizeMask = 0x7FFFFFFF
	// refTypeBit marks a reference to another sidx rather than to a fragment.
	refTypeBit = 0x80000000
)

// parseMP4 reads the index of a fragmented MP4 file from its start.
//
// Parameters:
//   - head: the file's first bytes.
//
// Returns:
//   - mp4Index: the index.
//   - bool: whether head holds the moov box and a sidx box that lists fragments.
func parseMP4(head []byte) (mp4Index, bool) {
	index := mp4Index{frags: nil, header: -1}

	for at := 0; at+boxHeader <= len(head); {
		kind := string(head[at+4 : at+boxHeader])
		size, body := boxSize(head, at)

		if size <= 0 || size > len(head)-at {
			break
		}

		switch kind {
		case "moov":
			index.header = at + size
		case "sidx":
			index.frags = readSidx(head[at+body:at+size], at+size)
		case "moof", "mdat":
			return index, index.header > 0 && len(index.frags) > 0
		default:
			// Boxes such as ftyp come before the fragments and say nothing of them.
		}

		at += size
	}

	return index, index.header > 0 && len(index.frags) > 0
}

// boxSize reads the size of the box at a position.
//
// Parameters:
//   - head: the bytes.
//   - at: where the box starts.
//
// Returns:
//   - size: the box's whole size, or 0 when it is unknown, does not fit an int, or is smaller
//     than the box's own size and type.
//   - body: where its body starts, counted from at, or 0 with a size of 0.
//
//nolint:nonamedreturns // Same-type returns need names.
func boxSize(head []byte, at int) (size, body int) {
	size, body = int(binary.BigEndian.Uint32(head[at:])), boxHeader

	if size == 1 {
		if at+boxHeader+largeSize > len(head) {
			return 0, 0
		}

		size, body = readUint(head[at+boxHeader:at+boxHeader+largeSize]), boxHeader+largeSize
	}

	if size < body {
		// A box holds at least its own size and type, so a smaller size is malformed.
		return 0, 0
	}

	return size, body
}

// readSidx reads the fragments a sidx box lists.
//
// Parameters:
//   - body: the box's body.
//   - end: where the box ends in the file, which the first fragment's offset counts from.
//
// Returns:
//   - []cuePoint: the fragments, or nil for a box gofi cannot read, such as one that points at
//     other sidx boxes.
func readSidx(body []byte, end int) []cuePoint {
	head, ok := readSidxHead(body)
	if !ok {
		return nil
	}

	frags := make([]cuePoint, 0, head.count)
	pos, ticks := end+head.offset, head.start

	for i := range head.count {
		ref := body[head.refs+i*sidxRef:]
		kind := binary.BigEndian.Uint32(ref[0:4])

		if kind&refTypeBit != 0 {
			return nil
		}

		frags = append(frags, cuePoint{At: ticksAt(ticks, head.scale), Pos: int64(pos)})

		pos += int(kind & refSizeMask)
		ticks += int(binary.BigEndian.Uint32(ref[4:8]))
	}

	return frags
}

// readSidxHead reads the fields of a sidx box before its references: version 0 with 32-bit
// times, or version 1 with 64-bit ones.
//
// Parameters:
//   - body: the box's body.
//
// Returns:
//   - sidxHead: the fields.
//   - bool: whether the body holds them and every reference they count.
func readSidxHead(body []byte) (sidxHead, bool) {
	refs, width := sidxFixed, sidxNarrow
	if len(body) > 0 && body[0] == 1 {
		refs, width = sidxFixed+sidxWide, sidxWide
	}

	if len(body) < refs {
		return sidxHead{}, false
	}

	head := sidxHead{
		scale:  readUint(body[sidxScale:sidxTimes]),
		start:  readUint(body[sidxTimes : sidxTimes+width]),
		offset: readUint(body[sidxTimes+width : sidxTimes+2*width]),
		count:  int(binary.BigEndian.Uint16(body[refs-2 : refs])),
		refs:   refs,
	}

	ok := head.scale > 0 && head.start >= 0 && head.offset >= 0 && len(body) >= refs+head.count*sidxRef

	return head, ok
}

// ticksAt turns a time in a timescale's ticks into a duration.
//
// Parameters:
//   - ticks: the time.
//   - scale: the ticks in a second.
//
// Returns:
//   - [time.Duration]: the time.
func ticksAt(ticks, scale int) time.Duration {
	whole, part := ticks/scale, ticks%scale

	return time.Duration(whole)*time.Second + time.Duration(part)*time.Second/time.Duration(scale)
}
