// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package hls

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	mpegtags "github.com/nicholas-fedor/mp3-decoder/container"

	"github.com/nicholas-fedor/gofi/internal/stream/hls/playlist"
)

// container is the format of a stream's segments.
type container int

// segmentBody is one segment being read.
type segmentBody struct {
	// reader reads the segment's bytes after its ID3 tag.
	reader *bufio.Reader
	// body is the response body.
	body io.ReadCloser
	// cancel ends the segment's request.
	cancel context.CancelFunc
}

// Segment formats. The zero value means not known yet.
const (
	// containerTS is MPEG-TS, which ffmpeg demuxes.
	containerTS container = iota + 1
	// containerADTS is packed AAC in ADTS frames.
	containerADTS
	// containerMP3 is packed MP3.
	containerMP3
	// containerMP4 is fragmented MP4 after its initialization section, which ffmpeg demuxes.
	containerMP4
)

// Reading segments.
const (
	// peekSize is the buffer each segment is read through, enough to look at its start.
	peekSize = 4 << 10
	// sniffSize is how many bytes tell a segment's format.
	sniffSize = 8
	// maxID3 is the largest ID3 tag read for its title, above which one is skipped unread.
	maxID3 = 1 << 20
	// tsSync is the byte every MPEG-TS packet starts with.
	tsSync = 0x47
	// frameSync starts the sync word of an ADTS or MPEG audio frame.
	frameSync = 0xff
	// adtsMask keeps the sync bits and the layer of an ADTS header's second byte.
	adtsMask = 0xf6
	// adtsSync is what the 0xf6 mask keeps of an ADTS header, the sync bits and layer 0.
	adtsSync = 0xf0
	// mpegMask keeps the sync bits of an MPEG audio header's second byte.
	mpegMask = 0xe0
	// layerShift and layerMask take the layer out of an MPEG audio header's second byte.
	layerShift, layerMask = 1, 0x03
	// boxType is where an MP4 box's type starts.
	boxType = 4
	// frameHead is how many bytes hold the sync word of an audio frame.
	frameHead = 2
)

var (
	// errFragmentedMP4 is returned for a stream of fragmented MP4 segments that the caller did not
	// ask to read with [Options.Fragmented], or a live one.
	errFragmentedMP4 = errors.New("the stream sends fragmented MP4 segments, which gofi does not play")
	// errUnknownSegment is returned for a stream whose segments are in a format gofi does not know.
	errUnknownSegment = errors.New("the stream's segments are in a format gofi does not play")
)

// mp4Boxes are the box types a fragmented MP4 segment starts with.
var mp4Boxes = []string{"ftyp", "styp", "moof", "sidx"}

// release closes the segment's body and ends its request.
func (b *segmentBody) release() {
	_ = b.body.Close()

	b.cancel()
}

// openNext opens the next segment queued, reloading the playlist while none is, and skips the
// segments the playlist marks missing.
//
// Returns:
//   - *segmentBody: the segment, after its ID3 tag.
//   - error: a bare [io.EOF] after the last segment of a playlist that ends, or the failure to
//     reload the playlist or to open the segment.
func (s *Stream) openNext() (*segmentBody, error) {
	for {
		for len(s.pending) == 0 {
			if s.ended {
				s.finished.Store(true)

				return nil, io.EOF
			}

			err := s.reload()
			if err != nil {
				return nil, err
			}
		}

		next := s.pending[0]

		s.pending = s.pending[1:]

		if next.Gap {
			continue
		}

		return s.openSegment(next)
	}
}

// openSegment fetches a segment and takes the title out of its ID3 tag or its EXTINF tag. On the
// stream's first segment, it tells the segments' format from its first bytes.
//
// Parameters:
//   - next: the segment.
//
// Returns:
//   - *segmentBody: the segment, after its ID3 tag.
//   - error: the server's refusal, a refusal of fragmented MP4, a refusal of an unknown segment
//     format, or the redacted request failure.
func (s *Stream) openSegment(next playlist.Segment) (*segmentBody, error) {
	ctx, cancel := context.WithTimeout(s.ctx, segmentDeadline(s.target))

	resp, err := get(ctx, s.client, next.URI, s.opts.UserAgent, next) //nolint:bodyclose // The segment body closes it.
	if err != nil {
		cancel()

		return nil, s.failure("fetch segment", err)
	}

	var content io.Reader = resp.Body

	// The initialization section of fragmented MP4 goes first, once, so the segments that follow
	// read as one fragmented MP4 file.
	if s.init != nil {
		content, s.init = io.MultiReader(bytes.NewReader(s.init), resp.Body), nil
	}

	body := &segmentBody{reader: bufio.NewReaderSize(content, peekSize), body: resp.Body, cancel: cancel}

	title, err := s.prepare(body)
	if err != nil {
		body.release()

		return nil, err
	}

	s.report(firstOf(title, extinfTitle(next.Title)))

	return body, nil
}

// prepare reads past the ID3 tag at the start of a packed audio segment, and tells the segments'
// format from the stream's first segment. Fragmented MP4 segments are read as they are because the
// playlist told their format.
//
// Parameters:
//   - body: the segment.
//
// Returns:
//   - string: the title the segment's ID3 tag gives, or "".
//   - error: a refusal of fragmented MP4, a refusal of an unknown segment format, or the read failure.
func (s *Stream) prepare(body *segmentBody) (string, error) {
	var title string

	if s.kind == containerMP4 {
		return "", nil
	}

	if s.kind != containerTS {
		tag, err := readID3(body.reader)
		if err != nil {
			return "", s.failure("read segment", err)
		}

		title = id3Title(tag)
	}

	if s.kind == 0 {
		head, err := body.reader.Peek(sniffSize)
		if err != nil && !errors.Is(err, io.EOF) {
			return "", s.failure("read segment", err)
		}

		kind, err := sniff(head)
		if err != nil {
			return "", err
		}

		s.kind = kind
	}

	return title, nil
}

// readID3 reads the ID3v2 tag a segment starts with, if any. A tag larger than 1 MiB is skipped
// unread.
//
// Parameters:
//   - reader: the segment, at its start.
//
// Returns:
//   - []byte: the tag, or nil when the segment starts with none or the tag is too large.
//   - error: the read failure.
func readID3(reader *bufio.Reader) ([]byte, error) {
	head, err := reader.Peek(mpegtags.ID3v2HeaderSize)
	if err != nil {
		if errors.Is(err, io.EOF) {
			// A segment too short for a tag has none.
			return nil, nil
		}

		return nil, fmt.Errorf("read ID3 tag: %w", err)
	}

	size := mpegtags.ID3v2Size(head)

	switch {
	case size == 0:
		return nil, nil
	case size > maxID3:
		_, err = reader.Discard(size)
		if err != nil {
			return nil, fmt.Errorf("skip ID3 tag: %w", err)
		}

		return nil, nil
	default:
	}

	tag := make([]byte, 0, size)

	read, err := io.ReadFull(reader, tag[:size])
	if err != nil {
		return nil, fmt.Errorf("read ID3 tag: %w", err)
	}

	return tag[:read], nil
}

// sniff tells a segment's format from its first bytes.
//
// Parameters:
//   - head: the segment's first bytes after its ID3 tag.
//
// Returns:
//   - container: the format.
//   - error: a refusal of fragmented MP4 or a refusal of an unknown segment format.
func sniff(head []byte) (container, error) {
	switch {
	case len(head) >= 1 && head[0] == tsSync:
		return containerTS, nil
	case isFrame(head) && head[1]&adtsMask == adtsSync:
		return containerADTS, nil
	case isFrame(head) && (head[1]>>layerShift)&layerMask != 0:
		return containerMP3, nil
	case isMP4(head):
		return 0, errFragmentedMP4
	default:
		return 0, errUnknownSegment
	}
}

// isFrame reports whether bytes start with the sync word of an ADTS or MPEG audio frame.
//
// Parameters:
//   - head: the bytes.
//
// Returns:
//   - bool: whether they do.
func isFrame(head []byte) bool {
	return len(head) >= frameHead && head[0] == frameSync && head[1]&mpegMask == mpegMask
}

// isMP4 reports whether bytes start with a box of fragmented MP4.
//
// Parameters:
//   - head: the bytes.
//
// Returns:
//   - bool: whether they do.
func isMP4(head []byte) bool {
	return len(head) >= sniffSize && slices.Contains(mp4Boxes, string(head[boxType:sniffSize]))
}

// extinfTitle reads the title of an EXTINF tag. Some servers write it as attributes, such as
// title="Kerala",artist="Bonobo", and others as plain text.
//
// Parameters:
//   - raw: the text after the tag's duration and comma.
//
// Returns:
//   - string: Artist - Title, the title alone, or "".
func extinfTitle(raw string) string {
	if !strings.Contains(raw, `title="`) {
		return raw
	}

	attrs := playlist.ParseAttributes(raw)

	switch title, artist := attrs["title"], attrs["artist"]; {
	case title == "":
		return ""
	case artist == "":
		return title
	default:
		return artist + titleSeparator + title
	}
}

// firstOf returns the first of two texts that is not empty.
//
// Parameters:
//   - first: the preferred text.
//   - second: the fallback.
//
// Returns:
//   - string: first, unless it is empty.
func firstOf(first, second string) string {
	if first != "" {
		return first
	}

	return second
}

// segmentDeadline returns how long a segment may take to arrive, which is 4 target durations,
// within 30 seconds and 2 minutes.
//
// Parameters:
//   - target: the playlist's target duration.
//
// Returns:
//   - [time.Duration]: the time the segment's request and body may take.
func segmentDeadline(target time.Duration) time.Duration {
	return min(max(segmentFloor, segmentTargets*target), segmentCeiling)
}
