// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package decode

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// checkedOgg reads an Ogg stream page by page and checks the Vorbis setup header of each
// logical stream as it passes, before the Vorbis decoder reads it. A chained stream, as an
// internet radio station sends, starts a logical stream with headers of its own at each track.
// So every one is checked, not only the first. Bytes between pages pass as they are.
type checkedOgg struct {
	// err ends the stream once what was checked has been read: a header the decoder would read
	// unsafely, or the source's failure, or a bare [io.EOF].
	err error
	// src is the stream.
	src io.Reader
	// streams follow the headers of each logical stream still in them, by its serial number.
	streams map[uint32]*oggHeaders
	// out holds bytes checked and not yet read.
	out []byte
	// in holds bytes read from src and not yet checked.
	in []byte
	// done counts the logical streams whose headers are through.
	done int
}

// oggHeaders follows the first three packets of a logical stream, Vorbis's headers.
type oggHeaders struct {
	// packet holds the packet being put together from its segments.
	packet []byte
	// seen counts the packets the stream has finished.
	seen int
	// vorbis reports whether the stream is Vorbis, as its first packet says.
	vorbis bool
}

// Ogg pages, and limits on what a check reads of them.
const (
	// oggPageHeader is the size of a page header before its segment table.
	oggPageHeader = 27
	// oggSegmentsAt is the offset of the number of entries in the segment table.
	oggSegmentsAt = 26
	// oggPageMagic starts every Ogg page.
	oggPageMagicText = "OggS"
	// oggHeaderTypeAt is the offset of the page's flags.
	oggHeaderTypeAt = 5
	// oggSerialAt is the offset of the logical stream's serial number.
	oggSerialAt = 14
	// oggBeginsStream flags the first page of a logical stream.
	oggBeginsStream = 0x02
	// oggLacingMax is the lacing value of a segment that a packet continues past.
	oggLacingMax = 255
	// oggVorbisHeaders is how many packets of a Vorbis stream are headers.
	oggVorbisHeaders = 3
	// oggSetupPacket is the place of the setup header among them.
	oggSetupPacket = 3
	// oggHeaderMax is the most a Vorbis header packet may take, far past an encoder's.
	oggHeaderMax = 4 << 20
	// oggMaxStreams is the most logical streams followed at once.
	oggMaxStreams = 8
	// oggReadChunk is how much is read from the source at a time.
	oggReadChunk = 32 << 10
	// oggFileCheckMax is the most of a file read to reach its first stream's setup header.
	oggFileCheckMax = 8 << 20
	// vorbisIdentMagic starts a Vorbis identification header.
	vorbisIdentMagic = "\x01vorbis"
	// mebibyte is the size of a MiB, which the limits are named in.
	mebibyte = 1 << 20
)

var (
	// errBadOgg is wrapped by the failure of an Ogg stream whose Vorbis headers the decoder
	// cannot read safely.
	errBadOgg = errors.New("malformed Vorbis header")
	// errBookSync is a codebook that does not start with the codebook sync pattern.
	errBookSync = errors.New("no sync pattern")
	// errBookEnds is a codebook the header ends within.
	errBookEnds = errors.New("the header ends within it")
	// errBookEmpty is a codebook with no entries.
	errBookEmpty = errors.New("no entries")
	// errBookLengths is a codebook whose code lengths do not reach its entries.
	errBookLengths = errors.New("its code lengths do not fit")
	// errBookLookup is a codebook whose lookup table the decoder cannot build.
	errBookLookup = errors.New("its lookup table is unusable")
)

// checkOgg checks the Vorbis setup header of each logical stream in an Ogg file or stream before
// the decoder reads it. A file is checked up to its first stream's setup header. Then it is read
// again from its start, so the decoder can seek it. A stream is checked as it is read.
//
// Parameters:
//   - src: the Ogg file or stream.
//
// Returns:
//   - [io.ReadCloser]: the file or stream from its start, whose Close closes src.
//   - error: the malformed header failure of Vorbis headers the decoder would read unsafely,
//     or the read failure.
func checkOgg(src io.ReadCloser) (io.ReadCloser, error) {
	seeker, ok := src.(io.ReadSeeker)
	if !ok {
		return struct {
			io.Reader
			io.Closer
		}{Reader: newCheckedOgg(src), Closer: src}, nil
	}

	checked := newCheckedOgg(io.LimitReader(seeker, oggFileCheckMax))

	for !checked.firstChecked() {
		_, err := checked.Read(make([]byte, oggReadChunk))
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return nil, err
		}
	}

	_, err := seeker.Seek(0, io.SeekStart)
	if err != nil {
		return nil, fmt.Errorf("check Ogg headers: %w", err)
	}

	return src, nil
}

// newCheckedOgg returns a reader that checks src's Vorbis headers as they pass.
//
// Parameters:
//   - src: the stream.
//
// Returns:
//   - *checkedOgg: the reader.
func newCheckedOgg(src io.Reader) *checkedOgg {
	return &checkedOgg{err: nil, src: src, streams: map[uint32]*oggHeaders{}, out: nil, in: nil, done: 0}
}

// Read reads bytes that have been checked.
//
// Parameters:
//   - dst: where the bytes go.
//
// Returns:
//   - int: how many bytes were read.
//   - error: the malformed header failure of Vorbis headers the decoder would read unsafely,
//     the source's failure, or a bare [io.EOF] at the end.
func (c *checkedOgg) Read(dst []byte) (int, error) {
	for len(c.out) == 0 {
		if c.err != nil {
			return 0, c.err
		}

		c.step()
	}

	read := copy(dst, c.out)

	c.out = c.out[read:]

	return read, nil
}

// firstChecked reports whether a file's check is done. It is done when one of these holds:
//   - the first logical stream's headers are all through.
//   - the stream is not Vorbis.
//   - the check ended.
//
// Returns:
//   - bool: whether a file's check is done.
func (c *checkedOgg) firstChecked() bool {
	return c.err != nil || c.done > 0
}

// more reads from the source, or passes on what is left once it ends.
func (c *checkedOgg) more() {
	chunk := make([]byte, oggReadChunk) //nolint:makezero // Filled by Read, not append.

	read, err := c.src.Read(chunk)

	c.in = append(c.in, chunk[:read]...)

	if err == nil {
		return
	}

	// What is left once the source ends passes as it is, a page cut short or not.
	c.out, c.in = c.in, nil

	c.err = io.EOF
	if !errors.Is(err, io.EOF) {
		c.err = fmt.Errorf("read Ogg stream: %w", err)
	}
}

// page takes in a page. A page that begins a logical stream starts following that stream. Each
// packet the page finishes of a followed stream's headers is checked. A stream is forgotten once
// its headers are through, so a chained stream of any number of tracks is followed.
//
// Parameters:
//   - page: the page, which starts with its magic.
//
// Returns:
//   - error: the malformed header failure of Vorbis headers the decoder would read unsafely.
func (c *checkedOgg) page(page []byte) error {
	serial := binary.LittleEndian.Uint32(page[oggSerialAt:])

	if page[oggHeaderTypeAt]&oggBeginsStream != 0 {
		if len(c.streams) >= oggMaxStreams {
			return fmt.Errorf("%w: more than %d logical streams at once", errBadOgg, oggMaxStreams)
		}

		c.streams[serial] = &oggHeaders{packet: nil, seen: 0, vorbis: true}
	}

	stream := c.streams[serial]
	if stream == nil {
		return nil
	}

	done, err := stream.take(page)
	if done {
		delete(c.streams, serial)

		c.done++
	}

	return err
}

// step checks the next page, or passes on the bytes before it.
func (c *checkedOgg) step() {
	at := bytes.Index(c.in, []byte(oggPageMagicText))

	switch {
	case at > 0:
		c.out, c.in = c.in[:at], c.in[at:]

		return
	case at < 0 && len(c.in) >= len(oggPageMagicText):
		// The bytes before a magic cut short at the end stay to be read with the rest of it.
		keep := len(oggPageMagicText) - 1

		c.out, c.in = c.in[:len(c.in)-keep], c.in[len(c.in)-keep:]

		return
	default:
	}

	length, complete := pageLength(c.in)
	if !complete {
		c.more()

		return
	}

	err := c.page(c.in[:length])
	if err != nil {
		c.err, c.in = err, nil

		return
	}

	c.out, c.in = c.in[:length], c.in[length:]
}

// finish takes in a packet of a stream's headers.
//
// Returns:
//   - error: the malformed header failure of a setup header the decoder would read unsafely.
func (h *oggHeaders) finish() error {
	packet := h.packet

	h.packet, h.seen = nil, h.seen+1

	switch h.seen {
	case 1:
		h.vorbis = bytes.HasPrefix(packet, []byte(vorbisIdentMagic))
	case oggSetupPacket:
		return checkVorbisSetup(packet)
	default:
	}

	return nil
}

// take takes in a page of the stream's headers, checking each packet it finishes.
//
// Parameters:
//   - page: the page.
//
// Returns:
//   - bool: true once the stream's headers are through or it is not Vorbis. It is also true when
//     a check failed.
//   - error: the malformed header failure of Vorbis headers the decoder would read unsafely.
func (h *oggHeaders) take(page []byte) (bool, error) {
	segments := int(page[oggSegmentsAt])
	body := page[oggPageHeader+segments:]

	for _, lacing := range page[oggPageHeader : oggPageHeader+segments] {
		h.packet = append(h.packet, body[:lacing]...)
		body = body[lacing:]

		if len(h.packet) > oggHeaderMax {
			return true, fmt.Errorf("%w: a header takes more than %d MiB", errBadOgg, oggHeaderMax/mebibyte)
		}

		if lacing == oggLacingMax {
			continue
		}

		err := h.finish()
		if err != nil || !h.vorbis || h.seen >= oggVorbisHeaders {
			return true, err
		}
	}

	return false, nil
}

// pageLength returns the length of the page at the start of buf.
//
// Parameters:
//   - buf: bytes that start with a page's magic.
//
// Returns:
//   - int: the page's length, once buf holds its segment table.
//   - bool: whether buf holds the whole page.
func pageLength(buf []byte) (int, bool) {
	if len(buf) < oggPageHeader {
		return 0, false
	}

	segments := int(buf[oggSegmentsAt])
	if len(buf) < oggPageHeader+segments {
		return 0, false
	}

	length := oggPageHeader + segments
	for _, lacing := range buf[oggPageHeader : oggPageHeader+segments] {
		length += int(lacing)
	}

	return length, len(buf) >= length
}
