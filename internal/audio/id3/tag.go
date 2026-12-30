// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package id3

import (
	"bufio"
	"encoding/binary"
	"io"

	"github.com/nicholas-fedor/mp3-decoder/container"
)

// tag is an ID3v2 tag being read, from its first frame on.
type tag struct {
	// seeker is the file when large frames can be passed over unread, or nil.
	seeker io.Seeker
	// buf reads the tag's frames.
	buf *bufio.Reader
	// stored is what the buffer reads from the file, up to the tag's end.
	stored *io.LimitedReader
	// head holds the frame header being parsed.
	head [frameHeaderSize]byte
	// version is the major version, from 2 to 4.
	version byte
	// unsynced reports whether every frame of an ID3v2.4 tag is unsynchronised.
	unsynced bool
}

// tagHeader is what a tag's header says.
type tagHeader struct {
	// size is the size of what follows the header.
	size int64
	// version is the major version, from 2 to 4.
	version byte
	// flags are the tag's flags.
	flags byte
}

// unsynchronised undoes the unsynchronisation of a tag, which puts a zero byte after each 0xFF byte that
// could start an audio frame.
type unsynchronised struct {
	// src is the unsynchronised tag.
	src io.Reader
	// marked reports whether the last byte was 0xFF.
	marked bool
}

// Tag headers.
const (
	// version2 is ID3v2.2, with three-character frame IDs.
	version2 = 2
	// version3 is ID3v2.3, with plain frame sizes.
	version3 = 3
	// version4 is ID3v2.4, with syncsafe frame sizes.
	version4 = 4
	// versionAt is the offset of the major version.
	versionAt = 3
	// flagsAt is the offset of the tag's flags.
	flagsAt = 5
	// sizeAt is the offset of the tag's size.
	sizeAt = 6
	// intSize is the size of the integers in a tag.
	intSize = 4
	// flagUnsynced flags an unsynchronised tag.
	flagUnsynced = 0x80
	// flagExtended flags an ID3v2.3 or ID3v2.4 tag with an extended header.
	flagExtended = 0x40
	// flagCompressed2 flags a compressed ID3v2.2 tag, which no program can read.
	flagCompressed2 = 0x40
	// syncsafeBits is how many bits each byte of a syncsafe integer holds.
	syncsafeBits = 7
	// unsyncedMark is the byte that a zero byte is put after.
	unsyncedMark = 0xFF
)

// Reading.
const (
	// bufferSize is how much of a tag is read at a time.
	bufferSize = 4 << 10
	// firstAlloc is the most memory taken for a frame before any of it is read.
	firstAlloc = 64 << 10
	// growth is how many times more memory each next part of a large frame takes.
	growth = 2
)

// open reads the start of a tag, up to its first frame.
//
// Parameters:
//   - src: the file, from its start.
//
// Returns:
//   - *tag: the tag.
//   - error: [io.EOF] for a file without a tag that can be read, or the read failure.
func open(src io.Reader) (*tag, error) {
	head, err := readTagHeader(src)
	if err != nil {
		return nil, err
	}

	stored := &io.LimitedReader{R: src, N: head.size}
	opened := &tag{
		seeker: nil, buf: bufio.NewReaderSize(stored, bufferSize), stored: stored, head: [frameHeaderSize]byte{},
		version: head.version, unsynced: head.flags&flagUnsynced != 0,
	}

	// Up to ID3v2.3, the frame sizes count the bytes from before the unsynchronisation of the whole tag. An
	// ID3v2.4 tag's frames are unsynchronised one by one.
	if opened.unsynced && opened.version != version4 {
		opened.buf.Reset(&unsynchronised{src: stored, marked: false})
	} else if seeker, ok := src.(io.Seeker); ok {
		opened.seeker = seeker
	}

	if head.flags&flagExtended != 0 {
		err = opened.skipExtended()
	}

	if err != nil {
		return nil, err
	}

	return opened, nil
}

// readTagHeader reads the header of a tag.
//
// Parameters:
//   - src: the file, from its start.
//
// Returns:
//   - tagHeader: the header.
//   - error: [io.EOF] for a file without a tag that can be read, or the read failure.
func readTagHeader(src io.Reader) (tagHeader, error) {
	buf := make([]byte, container.ID3v2HeaderSize) //nolint:makezero // Filled by io.ReadFull, not append.

	_, err := io.ReadFull(src, buf)
	if err != nil {
		return tagHeader{}, readFailure(err)
	}

	size, _ := syncsafe(buf[sizeAt:])
	head := tagHeader{size: size, version: buf[versionAt], flags: buf[flagsAt]}

	if container.ID3v2Size(buf) == 0 || head.version < version2 || head.version > version4 {
		return tagHeader{}, io.EOF
	}

	if head.version == version2 && head.flags&flagCompressed2 != 0 {
		return tagHeader{}, io.EOF
	}

	return head, nil
}

// fill reads the next bytes of the tag.
//
// Parameters:
//   - buf: the buffer to fill.
//
// Returns:
//   - error: [io.EOF] when the tag or the file ends first, or the read failure.
func (t *tag) fill(buf []byte) error {
	_, err := io.ReadFull(t.buf, buf)

	return readFailure(err)
}

// read reads the next bytes of the tag. It takes memory as it reads, since a damaged tag can claim more
// than the file has.
//
// Parameters:
//   - size: how many bytes to read.
//
// Returns:
//   - []byte: the bytes.
//   - error: [io.EOF] when the tag or the file ends first, or the read failure.
func (t *tag) read(size int64) ([]byte, error) {
	body := make([]byte, min(size, firstAlloc)) //nolint:makezero // Filled by io.ReadFull, not append.
	read := 0

	for {
		err := t.fill(body[read:])
		if err != nil {
			return nil, err
		}

		read = len(body)
		if int64(read) == size {
			return body, nil
		}

		grown := make([]byte, min(size, growth*int64(read))) //nolint:makezero // Filled by copy and io.ReadFull.
		copy(grown, body)

		body = grown
	}
}

// remaining returns how much of the tag is left at most.
//
// Returns:
//   - int64: how many bytes, which can be too many for an unsynchronised tag.
func (t *tag) remaining() int64 {
	return t.stored.N + int64(t.buf.Buffered())
}

// skip passes over the next bytes of the tag. It seeks past what is not in the buffer when that is large
// and the file can seek.
//
// Parameters:
//   - size: how many bytes to pass over.
//
// Returns:
//   - error: [io.EOF] when the tag or the file ends first, or the failure.
func (t *tag) skip(size int64) error {
	ahead := size - int64(t.buf.Buffered())

	if t.seeker == nil || ahead < bufferSize {
		_, err := io.CopyN(io.Discard, t.buf, size)

		return readFailure(err)
	}

	_, err := t.buf.Discard(t.buf.Buffered())
	if err != nil {
		return readFailure(err)
	}

	_, err = t.seeker.Seek(ahead, io.SeekCurrent)
	if err != nil {
		return readFailure(err)
	}

	t.stored.N -= ahead

	return nil
}

// skipExtended passes over the extended header.
//
// Returns:
//   - error: [io.EOF] for an extended header that does not fit the tag, or the read failure.
func (t *tag) skipExtended() error {
	buf := t.head[:intSize]

	err := t.fill(buf)
	if err != nil {
		return err
	}

	// ID3v2.4 counts the size field in the size, and ID3v2.3 leaves it out.
	size := int64(binary.BigEndian.Uint32(buf))

	if t.version == version4 {
		whole, ok := syncsafe(buf)
		if !ok || whole < intSize {
			return io.EOF
		}

		size = whole - intSize
	}

	if size > t.remaining() {
		return io.EOF
	}

	return t.skip(size)
}

// Read reads the tag as it was before its unsynchronisation.
//
// Parameters:
//   - buf: the buffer to fill.
//
// Returns:
//   - int: how many bytes were read.
//   - error: [io.EOF] at the tag's end, or the read failure.
func (u *unsynchronised) Read(buf []byte) (int, error) {
	for {
		read, err := u.src.Read(buf)

		kept := u.undo(buf[:read])
		if kept > 0 || err != nil || len(buf) == 0 {
			return kept, err //nolint:wrapcheck // io.EOF must stay bare.
		}
	}
}

// undo takes out the zero bytes in place. It goes on from the bytes of the call before.
//
// Parameters:
//   - data: the bytes.
//
// Returns:
//   - int: how many bytes are left, from the start.
func (u *unsynchronised) undo(data []byte) int {
	kept := 0

	for _, char := range data {
		if u.marked && char == 0 {
			u.marked = false

			continue
		}

		u.marked = char == unsyncedMark
		data[kept] = char
		kept++
	}

	return kept
}

// syncsafe decodes a syncsafe integer, whose bytes hold seven bits each.
//
// Parameters:
//   - data: the four bytes.
//
// Returns:
//   - int64: the integer.
//   - bool: false when a byte uses its eighth bit.
func syncsafe(data []byte) (int64, bool) {
	var value int64

	for _, char := range data[:intSize] {
		if char>>syncsafeBits != 0 {
			return 0, false
		}

		value = value<<syncsafeBits | int64(char)
	}

	return value, true
}
