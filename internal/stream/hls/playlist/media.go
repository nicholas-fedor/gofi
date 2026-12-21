// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"cmp"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Media is a media playlist, the segments of one stream in order.
type Media struct {
	// Init is the initialization section of fragmented MP4 segments that an EXT-X-MAP tag names, or
	// nil.
	Init *Segment
	// Segments are the segments, oldest first.
	Segments []Segment
	// Target is the longest a segment lasts, which paces the reloads of a live playlist.
	Target time.Duration
	// Ended reports that the playlist has an EXT-X-ENDLIST tag, so no segment follows the last.
	Ended bool
}

// Segment is one media segment.
type Segment struct {
	// URI is the segment's address.
	URI *url.URL
	// Title is the title of its EXTINF tag, or "".
	Title string
	// Duration is how long the segment plays.
	Duration time.Duration
	// Sequence is the segment's media sequence number.
	Sequence int64
	// Offset is the first byte of the segment's sub-range of its resource, or -1 for the whole
	// resource.
	Offset int64
	// Length is the length of the sub-range, or 0 for the whole resource.
	Length int64
	// Gap reports that the segment is missing, as an EXT-X-GAP tag says, so it is skipped.
	Gap bool
}

// mediaParser parses the lines of a media playlist.
type mediaParser struct {
	// base is the playlist's address.
	base *url.URL
	// parsed is the playlist so far.
	parsed *Media
	// next is the segment the tags since the last URI describe.
	next Segment
	// sequence is the media sequence number of the next segment.
	sequence int64
	// rangeEnd is the byte after the previous segment's sub-range.
	rangeEnd int64
	// described reports whether an EXTINF tag describes the next segment.
	described bool
}

// mediaTag handles one tag of a media playlist.
type mediaTag func(p *mediaParser, value string) error

// Values of the EXT-X-KEY and EXT-X-MAP tags.
const (
	// maxSegmentSeconds is the longest a segment or a target duration may be, a day. That is far
	// past any real stream's seconds and short of what a duration overflows at.
	maxSegmentSeconds = 24 * 60 * 60
	// keyMethod is the attribute for the encryption method.
	keyMethod = "METHOD"
	// keyNone is the method of segments that are not encrypted.
	keyNone = "NONE"
	// keyFormat is the attribute for the key's format, which a DRM system sets.
	keyFormat = "KEYFORMAT"
	// identityFormat is the key format of a key served as it is, with no DRM system.
	identityFormat = "identity"
	// sampleAES starts the methods that encrypt samples, which DRM systems use.
	sampleAES = "SAMPLE-AES"
	// keyURI is the attribute for an initialization section's address.
	keyURI = "URI"
	// keyRange is the attribute for an initialization section's sub-range.
	keyRange = "BYTERANGE"
)

// mediaTags are the handlers of the media playlist tags gofi reads, the others being skipped.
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
//   - *[Media]: the playlist.
//   - error: [ErrEncrypted], or [ErrBadPlaylist] for a tag that does not parse, a segment without
//     an EXTINF tag, or a playlist without a target duration.
func parseMedia(base *url.URL, lines []string) (*Media, error) {
	parser := &mediaParser{
		base: base, parsed: &Media{Segments: nil, Init: nil, Target: 0, Ended: false}, next: NewSegment(),
		sequence: 0, rangeEnd: 0, described: false,
	}

	for _, line := range lines {
		err := parser.line(line)
		if err != nil {
			return nil, err
		}
	}

	if parser.parsed.Target <= 0 {
		return nil, fmt.Errorf("%w: no target duration", ErrBadPlaylist)
	}

	return parser.parsed, nil
}

// byteRange reads an EXT-X-BYTERANGE tag, which makes the next segment a sub-range of its resource,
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

	p.next.Offset, p.next.Length = offset, length
	p.rangeEnd = offset + length

	return nil
}

// end reads an EXT-X-ENDLIST tag.
//
// Returns:
//   - error: nil.
func (p *mediaParser) end(string) error {
	p.parsed.Ended = true

	return nil
}

// fragmented reads an EXT-X-MAP tag, which gives the address of the initialization section of
// fragmented MP4 segments, and its sub-range when it has one. A stream refuses the playlist unless
// it reads fragmented MP4.
//
// Parameters:
//   - value: the tag's attribute list, such as URI="init.mp4".
//
// Returns:
//   - error: [ErrBadPlaylist] for a tag without a URI, a range that does not parse, or a second
//     initialization section.
func (p *mediaParser) fragmented(value string) error {
	attrs := ParseAttributes(value)

	uri, err := resolve(p.base, attrs[keyURI])
	if attrs[keyURI] == "" || err != nil {
		return fmt.Errorf("%w: an EXT-X-MAP tag names no initialization section", ErrBadPlaylist)
	}

	section, err := initSection(uri, attrs[keyRange])
	if err != nil {
		return err
	}

	if had := p.parsed.Init; had != nil && (had.URI.String() != uri.String() || had.Offset != section.Offset) {
		return fmt.Errorf("%w: the playlist names more than one initialization section", ErrBadPlaylist)
	}

	p.parsed.Init = &section

	return nil
}

// initSection returns an initialization section, with its address and the sub-range its EXT-X-MAP
// tag names, if any.
//
// Parameters:
//   - uri: the section's address.
//   - span: the tag's BYTERANGE attribute, such as 720@0, or "" for the whole resource.
//
// Returns:
//   - [Segment]: the section.
//   - error: [ErrBadPlaylist] for a range that does not parse.
func initSection(uri *url.URL, span string) (Segment, error) {
	section := NewSegment()

	section.URI = uri

	if span == "" {
		return section, nil
	}

	lengthText, offsetText, _ := strings.Cut(span, "@")

	length, lengthErr := strconv.ParseInt(lengthText, 10, 64)
	offset, offsetErr := strconv.ParseInt(cmp.Or(offsetText, "0"), 10, 64)

	if lengthErr != nil || offsetErr != nil || length <= 0 || offset < 0 {
		return Segment{}, fmt.Errorf("%w: initialization range %q", ErrBadPlaylist, span)
	}

	section.Offset, section.Length = offset, length

	return section, nil
}

// inf reads the next segment's duration and title from an EXTINF tag.
//
// Parameters:
//   - value: the tag's value, such as 6.006,Title.
//
// Returns:
//   - error: [ErrBadPlaylist] for a duration that does not parse.
func (p *mediaParser) inf(value string) error {
	durationText, title, _ := strings.Cut(value, ",")

	// The comparisons refuse NaN too, and the bound keeps the duration from overflowing.
	seconds, err := strconv.ParseFloat(strings.TrimSpace(durationText), 64)
	if err != nil || !(seconds >= 0 && seconds <= maxSegmentSeconds) {
		return fmt.Errorf("%w: segment duration %q", ErrBadPlaylist, durationText)
	}

	p.next.Duration = time.Duration(seconds * float64(time.Second))
	p.next.Title = strings.TrimSpace(title)
	p.described = true

	return nil
}

// key reads an EXT-X-KEY tag, refusing any encryption. A key with a SAMPLE-AES method or a key
// format other than the identity one is for a DRM system, and is refused as DRM.
//
// Parameters:
//   - value: the tag's attribute list.
//
// Returns:
//   - error: [ErrEncrypted] for a method other than NONE, which also matches [ErrDRM] for a DRM
//     key.
func (*mediaParser) key(value string) error {
	attrs := ParseAttributes(value)

	method := attrs[keyMethod]

	switch {
	case method == keyNone:
		return nil
	case strings.HasPrefix(method, sampleAES), attrs[keyFormat] != "" && attrs[keyFormat] != identityFormat:
		return fmt.Errorf("%w: %w: %s", ErrEncrypted, ErrDRM, method)
	default:
		return fmt.Errorf("%w: %s", ErrEncrypted, method)
	}
}

// line reads one line, which is a tag, a comment, or the URI of a segment.
//
// Parameters:
//   - line: the line.
//
// Returns:
//   - error: the tag's failure, or [ErrBadPlaylist] for a segment the playlist breaks the format
//     for.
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

// markGap reads an EXT-X-GAP tag, which marks the next segment as missing.
//
// Returns:
//   - error: nil.
func (p *mediaParser) markGap(string) error {
	p.next.Gap = true

	return nil
}

// mediaSequence reads an EXT-X-MEDIA-SEQUENCE tag, the sequence number of the first segment.
//
// Parameters:
//   - value: the tag's value.
//
// Returns:
//   - error: [ErrBadPlaylist] for a number that does not parse, or one after a segment.
func (p *mediaParser) mediaSequence(value string) error {
	sequence, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil || sequence < 0 || len(p.parsed.Segments) > 0 {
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
	if err != nil || seconds <= 0 || seconds > maxSegmentSeconds {
		return fmt.Errorf("%w: target duration %q", ErrBadPlaylist, value)
	}

	p.parsed.Target = time.Duration(seconds) * time.Second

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

	p.next.URI, p.next.Sequence = uri, p.sequence
	p.parsed.Segments = append(p.parsed.Segments, p.next)

	p.sequence++

	p.next, p.described = NewSegment(), false

	return nil
}

// NewSegment returns a segment before any tag describes it, which is the whole of its resource.
//
// Returns:
//   - [Segment]: the segment.
func NewSegment() Segment {
	return Segment{URI: nil, Title: "", Duration: 0, Sequence: 0, Offset: -1, Length: 0, Gap: false}
}
