// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package id3

import (
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"iter"
)

// Frame is one frame of an ID3v2 tag.
type Frame struct {
	// ID is the frame's four-character ID, such as TIT2. An ID3v2.2 frame has the ID of the later
	// frame with the same meaning.
	ID string
	// body is the frame's content.
	body []byte
	// short reports whether the frame is an ID3v2.2 one, whose pictures have another layout.
	short bool
}

// frameHeader is what a frame's header says.
type frameHeader struct {
	// id is the frame's ID, as [Frame] has it.
	id string
	// size is the size of the frame's content.
	size int64
	// prefix is how many bytes of the content come before the text or the picture.
	prefix int
	// unsynced reports whether the frame alone is unsynchronised.
	unsynced bool
	// opaque reports whether the content is compressed or encrypted.
	opaque bool
}

// Frame headers.
const (
	// shortHeaderSize is the size of an ID3v2.2 frame header.
	shortHeaderSize = 6
	// shortIDSize is the size of an ID3v2.2 frame ID.
	shortIDSize = 3
	// frameHeaderSize is the size of an ID3v2.3 or ID3v2.4 frame header.
	frameHeaderSize = 10
	// frameIDSize is the size of an ID3v2.3 or ID3v2.4 frame ID.
	frameIDSize = 4
	// frameFlagsAt is the offset of the flags that say how the content is stored.
	frameFlagsAt = 9
	// groupSize is the size of the group number in front of a grouped frame's content.
	groupSize = 1
	// lengthSize is the size of the length that can come in front of an ID3v2.4 frame's content.
	lengthSize = 4
)

// Flags of an ID3v2.3 frame.
const (
	// flagOpaque3 flags a compressed or an encrypted frame.
	flagOpaque3 = 0x80 | 0x40
	// flagGrouped3 flags a frame with a group number.
	flagGrouped3 = 0x20
)

// Flags of an ID3v2.4 frame.
const (
	// flagGrouped4 flags a frame with a group number.
	flagGrouped4 = 0x40
	// flagOpaque4 flags a compressed or an encrypted frame.
	flagOpaque4 = 0x08 | 0x04
	// flagUnsynced4 flags an unsynchronised frame.
	flagUnsynced4 = 0x02
	// flagLength4 flags a frame whose length comes in front of its content.
	flagLength4 = 0x01
)

// shortIDs gives the later ID of each ID3v2.2 frame that has one gofi reads. The sort frames are the
// ones iTunes writes.
var shortIDs = map[string]string{
	"TT2": "TIT2", "TP1": "TPE1", "TP2": "TPE2", "TAL": "TALB", "TCO": "TCON", "TRK": "TRCK", "TPA": "TPOS",
	"TYE": "TYER", "TST": "TSOT", "TSP": "TSOP", "TSA": "TSOA", "TS2": "TSO2", "TXX": "TXXX", "ULT": "USLT",
	"PIC": "APIC",
}

// Frames yields the wanted frames of the ID3v2 tag at the start of a file, in order. A
// file without a tag yields none, and a damaged tag yields the frames before the damage.
//
// It leaves out compressed and encrypted frames.
//
// Parameters:
//   - src: the file, from its start. Large frames that are left out are not read when it can seek.
//   - limit: gives the size in bytes above which the next frame is left out, by its ID. It gives 0
//     to leave out a frame of any size.
//
// Returns:
//   - [iter.Seq2][Frame, error]: the frames. A read failure comes last, with the zero Frame.
func Frames(src io.Reader, limit func(id string) int64) iter.Seq2[Frame, error] {
	return func(yield func(Frame, error) bool) {
		tag, err := open(src)

		for err == nil {
			var frame Frame

			frame, err = tag.next(limit)
			if err == nil && !yield(frame, nil) {
				return
			}
		}

		if !errors.Is(err, io.EOF) {
			yield(Frame{}, err)
		}
	}
}

// next reads the next frame that is asked for.
//
// Parameters:
//   - limit: gives the size above which a frame is left out, by its ID.
//
// Returns:
//   - Frame: the frame.
//   - error: [io.EOF] at the end of the tag or at damage, or the read failure.
func (t *tag) next(limit func(id string) int64) (Frame, error) {
	for {
		head, err := t.frameHeader()
		if err != nil {
			return Frame{}, err
		}

		if !head.readable() || head.size > limit(head.id) {
			err = t.skip(head.size)
			if err != nil {
				return Frame{}, err
			}

			continue
		}

		body, err := t.read(head.size)
		if err != nil {
			return Frame{}, err
		}

		body = body[head.prefix:]

		if head.unsynced {
			var filter unsynchronised

			body = body[:filter.undo(body)]
		}

		return Frame{ID: head.id, body: body, short: t.version == version2}, nil
	}
}

// frameHeader reads the header of the next frame.
//
// Returns:
//   - frameHeader: the header.
//   - error: [io.EOF] at the end of the tag, at its padding, or at a header that makes no sense, or
//     the read failure.
func (t *tag) frameHeader() (frameHeader, error) {
	size := frameHeaderSize
	if t.version == version2 {
		size = shortHeaderSize
	}

	buf := t.head[:size]

	err := t.fill(buf)
	if err != nil {
		return frameHeader{}, err
	}

	// Padding follows the frames. An odd ID still counts, since old taggers fill a short one up with a space or
	// a zero.
	if buf[0] == 0 {
		return frameHeader{}, io.EOF
	}

	head := t.parseFrameHeader(buf)
	if head.size > t.remaining() {
		return frameHeader{}, io.EOF
	}

	return head, nil
}

// parseFrameHeader parses a frame header of the tag's version.
//
// Parameters:
//   - buf: the header.
//
// Returns:
//   - frameHeader: the header.
func (t *tag) parseFrameHeader(buf []byte) frameHeader {
	head := frameHeader{id: "", size: 0, prefix: 0, unsynced: false, opaque: false}

	if t.version == version2 {
		id := string(buf[:shortIDSize])

		head.id = cmp.Or(shortIDs[id], id)
		head.size = int64(buf[3])<<16 | int64(buf[4])<<8 | int64(buf[5])

		return head
	}

	head.id = string(buf[:frameIDSize])

	stored, flags := buf[frameIDSize:frameIDSize+intSize], buf[frameFlagsAt]

	if t.version == version3 {
		head.size = int64(binary.BigEndian.Uint32(stored))
		head.opaque = flags&flagOpaque3 != 0

		if flags&flagGrouped3 != 0 {
			head.prefix = groupSize
		}

		return head
	}

	size, ok := syncsafe(stored)
	if !ok {
		// Some versions of iTunes wrote plain sizes.
		size = int64(binary.BigEndian.Uint32(stored))
	}

	head.size = size
	head.opaque = flags&flagOpaque4 != 0
	head.unsynced = t.unsynced || flags&flagUnsynced4 != 0

	if flags&flagGrouped4 != 0 {
		head.prefix += groupSize
	}

	if flags&flagLength4 != 0 {
		head.prefix += lengthSize
	}

	return head
}

// readable reports whether the frame's content can be read. It has to be neither empty, compressed, nor
// encrypted.
//
// Returns:
//   - bool: whether it can.
func (h frameHeader) readable() bool {
	return !h.opaque && h.size > int64(h.prefix)
}

// readFailure returns the failure of a read inside a tag. A file that ends there only ends the tag.
//
// Parameters:
//   - err: the failure, or nil.
//
// Returns:
//   - error: nil, [io.EOF] for a file that ends, or the failure.
func readFailure(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return io.EOF
	default:
		return fmt.Errorf("read ID3 tag: %w", err)
	}
}
