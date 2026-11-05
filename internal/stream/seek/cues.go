// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package seek

import (
	"bytes"
	"context"
	"math"
	"math/bits"
	"time"

	"github.com/nicholas-fedor/gofi/internal/media"
)

// cuePoint is a point a decoder can start at: a time and the byte of the file it starts at.
type cuePoint struct {
	// At is the time.
	At time.Duration
	// Pos is the byte.
	Pos int64
}

// cueIndex is what the start of a file says about where to start it partway through.
type cueIndex struct {
	// webm is the index of a WebM file, or nil for an MP4 file.
	webm *webmIndex
	// points are the points a decoder can start at, in time order. A WebM file whose Cues lie
	// past its start has none until they are read from where the Cues start.
	points []cuePoint
	// header is where the file's header ends: the end of an MP4 file's moov box, or the start of
	// a WebM file's first Cluster.
	header int
}

// readIndex reads the index of a WebM or fragmented MP4 file from its first bytes.
//
// Parameters:
//   - head: the file's first bytes.
//
// Returns:
//   - cueIndex: the index.
//   - bool: whether head holds a header the index can be read from.
func readIndex(head []byte) (cueIndex, bool) {
	if index, ok := parseMP4(head); ok {
		return cueIndex{webm: nil, points: index.frags, header: index.header}, true
	}

	index, ok := parseWebM(head)
	if !ok {
		return cueIndex{webm: nil, points: nil, header: 0}, false
	}

	return cueIndex{webm: &index, points: index.cues, header: index.cluster}, true
}

// addCues reads the points from the file's bytes from where its Cues start.
//
// Parameters:
//   - data: the file's bytes from where its Cues start.
func (x *cueIndex) addCues(data []byte) {
	if x.webm == nil {
		return
	}

	element, found := readElement(data, 0)
	if !found || element.id != idCues || element.size < 0 || element.size > len(data)-element.data {
		return
	}

	x.points = readCues(data[element.data:element.data+element.size], x.webm.segment, x.webm.scale)
}

// cuesStart returns where a WebM file's Cues start when they lie past its first bytes, as a file
// made for download keeps them after its Clusters.
//
// Returns:
//   - int64: the byte the Cues start at, or -1 when the points are already read or the file
//     names no Cues.
func (x *cueIndex) cuesStart() int64 {
	if x.webm == nil || len(x.points) > 0 || x.webm.cuesAt < 0 {
		return -1
	}

	return int64(x.webm.segment + x.webm.cuesAt)
}

// headerOf returns the bytes a stream started at one of the points must begin with. For an MP4
// file, those are its boxes up to the end of its moov box. For a WebM file, they are its elements
// before its first Cluster, with the Segment's size marked unknown. Such a stream holds fewer
// bytes than the size says.
//
// Parameters:
//   - head: the file's first bytes, which the index was read from.
//
// Returns:
//   - []byte: a copy of the header.
func (x *cueIndex) headerOf(head []byte) []byte {
	if x.webm == nil {
		return bytes.Clone(head[:x.header])
	}

	return x.webm.header(head)
}

// startAt returns the point a range for offset starts at: the last point at or before offset
// that lies between the end of the file's header and the end of the file. A point the file holds
// no byte at, such as one of an index that names more of the file than its server sends, would
// start a range the server refuses. A point inside the header names no Cluster or fragment, and a
// range from it would repeat the header that goes in front.
//
// Parameters:
//   - offset: where to start in the track.
//   - size: the file's size in bytes, or -1 when it is unknown.
//
// Returns:
//   - cuePoint: the point, or the zero point when none fits.
func (x *cueIndex) startAt(offset time.Duration, size int64) cuePoint {
	var start cuePoint

	for _, point := range x.points {
		if point.At > offset {
			break
		}

		if point.Pos >= int64(x.header) && (size < 0 || point.Pos < size) {
			start = point
		}
	}

	return start
}

// indexed plans a WebM or fragmented MP4 file by its index: after the file's header, from the
// last point at or before offset that lies inside the file. Cues that lie past the head are
// fetched, up to 1 MiB of them. A file whose Cues cannot be read opens from its start.
//
// Parameters:
//   - ctx: bounds the fetch of the Cues.
//   - offset: where to start in the track.
//
// Returns:
//   - *Plan: the plan, from the file's start when no point lies at or before offset.
//   - bool: whether the file is a WebM or fragmented MP4 file with an index.
func (f *file) indexed(ctx context.Context, offset time.Duration) (*Plan, bool) {
	index, ok := readIndex(f.head)
	if !ok {
		return nil, false
	}

	if at := index.cuesStart(); at >= 0 {
		// The Cues lie past the head, such as at the end of a file made for download rather than
		// for streaming.
		count := int64(maxHeader)
		if f.size >= 0 {
			count = min(count, f.size-at)
		}

		data, err := f.at(ctx, at, int(count))
		if err == nil {
			index.addCues(data)
		}
	}

	codec := media.CodecM4A
	if index.webm != nil {
		codec = media.CodecWebM
	}

	start := index.startAt(offset, f.size)
	cut := &Plan{align: nil, prefix: nil, Codec: codec, First: start.Pos, Last: -1, Start: start.At, Length: 0}

	if cut.First == 0 {
		// No point past the header lies at or before offset, so the file opens whole, from its
		// start.
		cut.Start = 0

		return cut, true
	}

	cut.prefix = index.headerOf(f.head)

	return cut, true
}

// ticksAt turns a count of ticks into a time, where each tick lasts num/den nanoseconds. The
// product is worked out in 128 bits, so only a time past what a [time.Duration] holds, about 292
// years, fails to fit.
//
// Parameters:
//   - ticks: the count of ticks.
//   - num: the nanoseconds in den ticks.
//   - den: the ticks that last num nanoseconds.
//
// Returns:
//   - [time.Duration]: the time, rounded down to a nanosecond.
//   - bool: whether the time fits a Duration, with ticks not negative and num and den above 0.
func ticksAt(ticks, num, den int) (time.Duration, bool) {
	if ticks < 0 || num <= 0 || den <= 0 {
		return 0, false
	}

	hi, lo := bits.Mul64(uint64(ticks), uint64(num))
	if hi >= uint64(den) {
		// The quotient would not fit 64 bits.
		return 0, false
	}

	quo, _ := bits.Div64(hi, lo, uint64(den))
	if quo > math.MaxInt64 {
		return 0, false
	}

	return time.Duration(quo), true
}
