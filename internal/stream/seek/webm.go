// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package seek

import (
	"bytes"
	"math"
	"time"
)

// webmIndex is what the start of a WebM file says about where to start it partway through. It
// holds the header up to the first Cluster. It holds the cue points from the file's Cues, which
// name the Clusters a decoder can start at.
type webmIndex struct {
	// cues are the cue points, in time order.
	cues []cuePoint
	// segment is where the Segment's data starts, which every position counts from.
	segment int
	// cluster is where the first Cluster starts, so the bytes before it are the header.
	cluster int
	// cuesAt is where the SeekHead says the Cues start, counted from segment, or -1.
	cuesAt int
	// scale is the length of one timestamp tick in nanoseconds. It is 0 for a file that names 0,
	// which RFC 9559 forbids, and -1 for one too large for an int. A scale below 1 drops the cues.
	scale int
	// sizeAt is where the Segment's size field lies.
	sizeAt int
	// sizeLen is the size field's length in bytes.
	sizeLen int
}

// The WebM element IDs gofi reads.
const (
	// idEBML is the EBML header.
	idEBML = 0x1A45DFA3
	// idSegment holds the rest of the file.
	idSegment = 0x18538067
	// idSeekHead lists where the Segment's top elements lie.
	idSeekHead = 0x114D9B74
	// idSeek is one SeekHead entry.
	idSeek = 0x4DBB
	// idSeekID is the ID of the element an entry points at.
	idSeekID = 0x53AB
	// idSeekPosition is where it lies, counted from the Segment's data.
	idSeekPosition = 0x53AC
	// idInfo holds the Segment's details.
	idInfo = 0x1549A966
	// idTimecodeScale is the length of one timestamp tick in nanoseconds.
	idTimecodeScale = 0x2AD7B1
	// idCues lists the cue points.
	idCues = 0x1C53BB6B
	// idCuePoint is one cue point.
	idCuePoint = 0xBB
	// idCueTime is its time in ticks.
	idCueTime = 0xB3
	// idCueTrackPositions says where a track's data for it lies.
	idCueTrackPositions = 0xB7
	// idCueClusterPosition is where its Cluster starts, counted from the Segment's data.
	idCueClusterPosition = 0xF1
	// idCluster is one Cluster of frames.
	idCluster = 0x1F43B675
	// defaultScale is the timestamp tick when the file names none: a millisecond.
	defaultScale = 1_000_000
)

// unknownSize is an eight-byte size field that marks a length unknown.
var unknownSize = []byte{0x01, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF}

// parseWebM reads the index of a WebM file from its start.
//
// Parameters:
//   - head: the file's first bytes.
//
// Returns:
//   - webmIndex: the index, whose cues are empty when they lie past head.
//   - bool: whether head holds a WebM header up to its first Cluster.
func parseWebM(head []byte) (webmIndex, bool) {
	segment, ok := findSegment(head)
	if !ok {
		return webmIndex{}, false
	}

	idLen := idLength(segment.id)
	index := webmIndex{
		cues: nil, segment: segment.data, cluster: -1, cuesAt: -1, scale: defaultScale,
		sizeAt: segment.start + idLen, sizeLen: segment.data - segment.start - idLen,
	}

	index.scan(head)

	return index, index.cluster > 0
}

// header returns the bytes before the first Cluster, with the Segment's size marked unknown,
// since a stream started partway through holds fewer bytes than the size says.
//
// Parameters:
//   - head: the file's first bytes.
//
// Returns:
//   - []byte: a copy of the header.
func (w *webmIndex) header(head []byte) []byte {
	init := bytes.Clone(head[:w.cluster])
	if w.sizeLen == len(unknownSize) {
		copy(init[w.sizeAt:], unknownSize)
	}

	return init
}

// read takes in one top element of the Segment.
//
// Parameters:
//   - data: the element's data.
//   - id: the element's ID.
func (w *webmIndex) read(data []byte, id int) {
	switch id {
	case idSeekHead:
		w.cuesAt = seekPosition(data, idCues)
	case idInfo:
		for _, child := range children(data) {
			// An empty TimestampScale reads as its default, as RFC 8794 has an empty element read.
			if child.id == idTimecodeScale && child.size > 0 {
				w.scale = readUint(data[child.data : child.data+child.size])
			}
		}
	case idCues:
		w.cues = readCues(data, w.segment, w.scale)
	default:
		// The other elements, such as the Tracks, play no part in where a Cluster starts.
	}
}

// scan reads the Segment's top elements up to its first Cluster.
//
// Parameters:
//   - head: the file's first bytes.
func (w *webmIndex) scan(head []byte) {
	for at := w.segment; at < len(head); {
		child, found := readElement(head, at)

		switch {
		case !found:
			return
		case child.id == idCluster:
			w.cluster = child.start

			return
		case child.size < 0 || child.size > len(head)-child.data:
			return
		default:
			w.read(head[child.data:child.data+child.size], child.id)

			at = child.data + child.size
		}
	}
}

// findSegment reads the EBML header at the start of a WebM file and finds the Segment after it.
//
// Parameters:
//   - head: the file's first bytes.
//
// Returns:
//   - ebml: the Segment.
//   - bool: whether head starts with an EBML header and a Segment.
func findSegment(head []byte) (ebml, bool) {
	header, ok := readElement(head, 0)
	if !ok || header.id != idEBML || header.size < 0 {
		return ebml{}, false
	}

	segment, ok := readElement(head, header.data+header.size)

	return segment, ok && segment.id == idSegment
}

// readCues reads the cue points of a Cues element. A cue point whose time does not fit a
// [time.Duration] is dropped, and so is every cue point of a scale below 1.
//
// Parameters:
//   - data: the Cues element's data.
//   - segment: where the Segment's data starts in the file.
//   - scale: the timestamp tick in nanoseconds.
//
// Returns:
//   - []cuePoint: the cue points with their positions in the file.
func readCues(data []byte, segment, scale int) []cuePoint {
	var cues []cuePoint

	for _, point := range children(data) {
		if point.id != idCuePoint {
			continue
		}

		fields := data[point.data : point.data+point.size]
		ticks, pos := 0, -1

		for _, field := range children(fields) {
			value := fields[field.data : field.data+field.size]

			switch field.id {
			case idCueTime:
				ticks = readUint(value)
			case idCueTrackPositions:
				pos = positionIn(value)
			default:
				// A cue point's other fields do not move where it starts.
			}
		}

		at, ok := tickTime(ticks, scale)
		if ok && pos >= 0 {
			cues = append(cues, cuePoint{At: at, Pos: int64(segment + pos)})
		}
	}

	return cues
}

// tickTime returns the time of a count of timestamp ticks.
//
// Parameters:
//   - ticks: the count of ticks.
//   - scale: the timestamp tick in nanoseconds.
//
// Returns:
//   - [time.Duration]: the ticks times the scale.
//   - bool: whether the time fits a Duration, with ticks not negative and scale above 0.
func tickTime(ticks, scale int) (time.Duration, bool) {
	if ticks < 0 || scale < 1 || ticks > math.MaxInt64/scale {
		return 0, false
	}

	return time.Duration(ticks * scale), true
}

// positionIn returns the Cluster position of a CueTrackPositions element.
//
// Parameters:
//   - data: the element's data.
//
// Returns:
//   - int: the position, counted from the Segment's data, or -1 when it names none.
func positionIn(data []byte) int {
	for _, field := range children(data) {
		if field.id == idCueClusterPosition {
			return readUint(data[field.data : field.data+field.size])
		}
	}

	return -1
}

// seekPosition returns where a SeekHead says an element lies.
//
// Parameters:
//   - data: the SeekHead's data.
//   - want: the ID of the element.
//
// Returns:
//   - int: its position, counted from the Segment's data, or -1 when the SeekHead does not
//     list it.
func seekPosition(data []byte, want int) int {
	for _, seek := range children(data) {
		if seek.id != idSeek {
			continue
		}

		fields := data[seek.data : seek.data+seek.size]
		id, pos := 0, -1

		for _, field := range children(fields) {
			value := fields[field.data : field.data+field.size]

			switch field.id {
			case idSeekID:
				id = readUint(value)
			case idSeekPosition:
				pos = readUint(value)
			default:
				// A Seek holds nothing else gofi reads.
			}
		}

		if id == want {
			return pos
		}
	}

	return -1
}
