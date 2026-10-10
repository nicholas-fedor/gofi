// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package hls

import (
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// media is a media playlist: the segments of one stream, in order.
type media struct {
	// segments are the segments, oldest first.
	segments []segment
	// target is the longest a segment lasts, which paces the reloads of a live playlist.
	target time.Duration
	// ended reports that the playlist holds an EXT-X-ENDLIST tag, so no segment follows the
	// last.
	ended bool
}

// segment is one media segment.
type segment struct {
	// uri is the segment's address.
	uri *url.URL
	// title is the title of its EXTINF tag, or "".
	title string
	// duration is how long the segment plays.
	duration time.Duration
	// sequence is the segment's media sequence number.
	sequence int64
	// offset is the first byte of the segment's sub-range of its resource, or -1 for the whole
	// resource.
	offset int64
	// length is the length of the sub-range, or 0 for the whole resource.
	length int64
	// gap reports that the segment is missing, as an EXT-X-GAP tag says, so it is skipped.
	gap bool
}

// mediaParser parses the lines of a media playlist.
type mediaParser struct {
	// base is the playlist's address.
	base *url.URL
	// parsed is the playlist so far.
	parsed *media
	// next is the segment the tags since the last URI describe.
	next segment
	// sequence is the media sequence number of the next segment.
	sequence int64
	// rangeEnd is the byte after the previous segment's sub-range.
	rangeEnd int64
	// described reports whether an EXTINF tag describes the next segment.
	described bool
}

// mediaTag handles one tag of a media playlist.
type mediaTag func(p *mediaParser, value string) error

// Values of the EXT-X-KEY tag.
const (
	// keyMethod is the attribute that names the encryption.
	keyMethod = "METHOD"
	// keyNone is the method of segments that are not encrypted.
	keyNone = "NONE"
)

// mediaTags are the handlers of the media playlist tags gofi reads. Other tags are skipped.
var mediaTags = map[string]mediaTag{
	infTag:                          (*mediaParser).inf,
	targetTag:                       (*mediaParser).targetDuration,
	"#EXT-X-MEDIA-SEQUENCE":         (*mediaParser).mediaSequence,
	"#EXT-X-BYTERANGE":              (*mediaParser).byteRange,
	"#EXT-X-KEY":                    (*mediaParser).key,
	"#EXT-X-MAP":                    (*mediaParser).fragmented,
	"#EXT-X-GAP":                    (*mediaParser).markGap,
	"#EXT-X-ENDLIST":                (*mediaParser).end,
	"#EXT-X-DISCONTINUITY":          (*mediaParser).skip,
	"#EXT-X-PROGRAM-DATE-TIME":      (*mediaParser).skip,
	"#EXT-X-DISCONTINUITY-SEQUENCE": (*mediaParser).skip,
}

// parseMedia parses the lines of a media playlist after its header.
//
// Parameters:
//   - base: the playlist's address, which its URIs resolve against.
//   - lines: the lines after #EXTM3U.
//
// Returns:
//   - *media: the playlist.
//   - error: [ErrEncrypted], [ErrFragmentedMP4], or [ErrBadPlaylist] for a tag that does not
//     parse, a segment without an EXTINF tag, or a playlist without a target duration.
func parseMedia(base *url.URL, lines []string) (*media, error) {
	parser := &mediaParser{
		base: base, parsed: &media{segments: nil, target: 0, ended: false}, next: newSegment(), sequence: 0,
		rangeEnd: 0, described: false,
	}

	for _, line := range lines {
		err := parser.line(line)
		if err != nil {
			return nil, err
		}
	}

	if parser.parsed.target <= 0 {
		return nil, fmt.Errorf("%w: no target duration", ErrBadPlaylist)
	}

	return parser.parsed, nil
}

// byteRange reads an EXT-X-BYTERANGE tag: the next segment is a sub-range of its resource,
// starting where the previous one ended unless the tag says where.
//
// Parameters:
//   - value: the tag's value, such as 1024@2048.
//
// Returns:
//   - error: [ErrBadPlaylist] for a range that does not parse.
func (p *mediaParser) byteRange(value string) error {
	lengthText, offsetText, hasOffset := strings.Cut(value, "@")

	length, err := strconv.ParseInt(lengthText, 10, 64)
	if err != nil || length <= 0 {
		return fmt.Errorf("%w: byte range %q", ErrBadPlaylist, value)
	}

	offset := p.rangeEnd

	if hasOffset {
		offset, err = strconv.ParseInt(offsetText, 10, 64)
		if err != nil || offset < 0 {
			return fmt.Errorf("%w: byte range %q", ErrBadPlaylist, value)
		}
	}

	p.next.offset, p.next.length = offset, length
	p.rangeEnd = offset + length

	return nil
}

// end reads an EXT-X-ENDLIST tag.
//
// Returns:
//   - error: nil.
func (p *mediaParser) end(string) error {
	p.parsed.ended = true

	return nil
}

// fragmented refuses an EXT-X-MAP tag, which names the initialization section of fragmented
// MP4 segments.
//
// Returns:
//   - error: [ErrFragmentedMP4].
func (*mediaParser) fragmented(string) error {
	return ErrFragmentedMP4
}

// inf reads an EXTINF tag: the next segment's duration and title.
//
// Parameters:
//   - value: the tag's value, such as 6.006,Title.
//
// Returns:
//   - error: [ErrBadPlaylist] for a duration that does not parse.
func (p *mediaParser) inf(value string) error {
	durationText, title, _ := strings.Cut(value, ",")

	seconds, err := strconv.ParseFloat(strings.TrimSpace(durationText), 64)
	if err != nil || seconds < 0 || math.IsInf(seconds, 0) {
		return fmt.Errorf("%w: segment duration %q", ErrBadPlaylist, durationText)
	}

	p.next.duration = time.Duration(seconds * float64(time.Second))
	p.next.title = strings.TrimSpace(title)
	p.described = true

	return nil
}

// key reads an EXT-X-KEY tag, refusing any encryption.
//
// Parameters:
//   - value: the tag's attribute list.
//
// Returns:
//   - error: [ErrEncrypted] for a method other than NONE.
func (*mediaParser) key(value string) error {
	method := parseAttributes(value)[keyMethod]
	if method != keyNone {
		return fmt.Errorf("%w: %s", ErrEncrypted, method)
	}

	return nil
}

// line reads one line: a tag, a comment, or the URI of a segment.
//
// Parameters:
//   - line: the line.
//
// Returns:
//   - error: the tag's failure, or [ErrBadPlaylist] for a segment the playlist breaks the
//     format for.
func (p *mediaParser) line(line string) error {
	if !strings.HasPrefix(line, "#") {
		return p.uri(line)
	}

	name, value := splitTag(line)

	handle, ok := mediaTags[name]
	if !ok {
		return nil
	}

	return handle(p, value)
}

// markGap reads an EXT-X-GAP tag: the next segment is missing.
//
// Returns:
//   - error: nil.
func (p *mediaParser) markGap(string) error {
	p.next.gap = true

	return nil
}

// mediaSequence reads an EXT-X-MEDIA-SEQUENCE tag: the sequence number of the first segment.
//
// Parameters:
//   - value: the tag's value.
//
// Returns:
//   - error: [ErrBadPlaylist] for a number that does not parse, or one after a segment.
func (p *mediaParser) mediaSequence(value string) error {
	sequence, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil || sequence < 0 || len(p.parsed.segments) > 0 {
		return fmt.Errorf("%w: media sequence %q", ErrBadPlaylist, value)
	}

	p.sequence = sequence

	return nil
}

// skip passes over a tag gofi does not need.
//
// Returns:
//   - error: nil.
func (*mediaParser) skip(string) error {
	return nil
}

// targetDuration reads an EXT-X-TARGETDURATION tag.
//
// Parameters:
//   - value: the tag's value, in whole seconds.
//
// Returns:
//   - error: [ErrBadPlaylist] for a duration that does not parse.
func (p *mediaParser) targetDuration(value string) error {
	seconds, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || seconds <= 0 {
		return fmt.Errorf("%w: target duration %q", ErrBadPlaylist, value)
	}

	p.parsed.target = time.Duration(seconds) * time.Second

	return nil
}

// uri reads the URI of a segment, which ends the tags that describe it.
//
// Parameters:
//   - line: the URI.
//
// Returns:
//   - error: [ErrBadPlaylist] for a URI that does not resolve or a segment without an EXTINF
//     tag.
func (p *mediaParser) uri(line string) error {
	if !p.described {
		return fmt.Errorf("%w: a segment has no EXTINF tag", ErrBadPlaylist)
	}

	uri, err := resolve(p.base, line)
	if err != nil {
		return err
	}

	p.next.uri, p.next.sequence = uri, p.sequence
	p.parsed.segments = append(p.parsed.segments, p.next)

	p.sequence++

	p.next, p.described = newSegment(), false

	return nil
}

// newSegment returns a segment no tag has described yet: the whole of its resource.
//
// Returns:
//   - segment: the segment.
func newSegment() segment {
	return segment{uri: nil, title: "", duration: 0, sequence: 0, offset: -1, length: 0, gap: false}
}
