// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cues

import (
	"bytes"
	"time"
)

// Point is a point a decoder can start at: a time and the byte of the file it starts at.
type Point struct {
	// At is the time.
	At time.Duration
	// Pos is the byte.
	Pos int64
}

// Index is what the start of a file says about where to start it partway through.
type Index struct {
	// webm is the index of a WebM file, or nil for an MP4 file.
	webm *webmIndex
	// Points are the points a decoder can start at, in time order. A WebM file whose Cues lie
	// past its start has none until [Index.ReadCues] reads them.
	Points []Point
	// mp4Header is where an MP4 file's header ends.
	mp4Header int
}

// Read reads the index of a WebM or fragmented MP4 file from its first bytes.
//
// Parameters:
//   - head: the file's first bytes.
//
// Returns:
//   - Index: the index.
//   - bool: whether head holds a header the index can be read from.
func Read(head []byte) (Index, bool) {
	if index, ok := parseMP4(head); ok {
		return Index{webm: nil, Points: index.frags, mp4Header: index.header}, true
	}

	index, ok := parseWebM(head)
	if !ok {
		return Index{webm: nil, Points: nil, mp4Header: 0}, false
	}

	return Index{webm: &index, Points: index.cues, mp4Header: 0}, true
}

// CuesAt returns where a WebM file's Cues start when they lie past its first bytes, as a file
// made for download keeps them after its Clusters.
//
// Returns:
//   - int64: the byte the Cues start at, or -1 when the points are already read or the file
//     names no Cues.
func (x *Index) CuesAt() int64 {
	if x.webm == nil || len(x.Points) > 0 || x.webm.cuesAt < 0 {
		return -1
	}

	return int64(x.webm.segment + x.webm.cuesAt)
}

// Header returns the bytes a stream started at one of the points must begin with: an MP4 file's
// boxes up to the end of its moov box, or a WebM file's elements before its first Cluster with
// the Segment's size marked unknown, since such a stream holds fewer bytes than the size says.
//
// Parameters:
//   - head: the file's first bytes, which Read read the index from.
//
// Returns:
//   - []byte: a copy of the header.
func (x *Index) Header(head []byte) []byte {
	if x.webm == nil {
		return bytes.Clone(head[:x.mp4Header])
	}

	return x.webm.header(head)
}

// ReadCues reads the points from the bytes at [Index.CuesAt].
//
// Parameters:
//   - data: the file's bytes from where its Cues start.
func (x *Index) ReadCues(data []byte) {
	if x.webm == nil {
		return
	}

	element, found := readElement(data, 0)
	if !found || element.id != idCues || element.size < 0 || element.size > len(data)-element.data {
		return
	}

	x.Points = readCues(data[element.data:element.data+element.size], x.webm.segment, x.webm.scale)
}
