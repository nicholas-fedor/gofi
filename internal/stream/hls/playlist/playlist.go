// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// Playlist is a parsed playlist: a master playlist, which lists the variants of a stream, or
// a media playlist, which lists its segments. Exactly one of the two is set.
type Playlist struct {
	// Master is the master playlist, or nil.
	Master *Master
	// Media is the media playlist, or nil.
	Media *Media
}

// Playlist tags that tell the two kinds apart.
const (
	// headerTag starts every playlist.
	headerTag = "#EXTM3U"
	// streamTag names a variant of a master playlist.
	streamTag = "#EXT-X-STREAM-INF"
	// targetTag gives a media playlist's target duration.
	targetTag = "#EXT-X-TARGETDURATION"
	// infTag gives a media segment's duration and title.
	infTag = "#EXTINF"
	// byteOrderMark is the UTF-8 byte order mark some servers put before the header.
	byteOrderMark = "\uFEFF"
)

var (
	// ErrNotHLS is returned for a playlist that is not an HLS playlist, such as a plain M3U list
	// of stream addresses.
	ErrNotHLS = errors.New("not an HLS playlist")
	// ErrBadPlaylist is returned for an HLS playlist that breaks the format.
	ErrBadPlaylist = errors.New("malformed HLS playlist")
	// ErrEncrypted is returned for a stream that encrypts its segments, which gofi does not
	// decrypt.
	ErrEncrypted = errors.New("the stream encrypts its segments, which gofi does not play")
	// ErrDRM is matched, beside [ErrEncrypted], by a stream whose key names a DRM system, such as
	// SAMPLE-AES with a Widevine or PlayReady key format, which gofi never plays.
	ErrDRM = errors.New("the stream is protected by DRM")
)

// Parse parses an HLS playlist.
//
// Parameters:
//   - base: the address the playlist came from, after redirects, which its relative URIs
//     resolve against.
//   - body: the playlist text.
//
// Returns:
//   - [Playlist]: the master or media playlist.
//   - error: [ErrNotHLS] for text that is not an HLS playlist, [ErrBadPlaylist] or
//     [ErrEncrypted].
func Parse(base *url.URL, body []byte) (Playlist, error) {
	lines := playlistLines(body)
	if len(lines) == 0 || lines[0] != headerTag {
		return Playlist{Master: nil, Media: nil}, ErrNotHLS
	}

	switch {
	case hasTag(lines, streamTag):
		parsed, err := parseMaster(base, lines[1:])
		if err != nil {
			return Playlist{Master: nil, Media: nil}, err
		}

		return Playlist{Master: parsed, Media: nil}, nil
	case hasTag(lines, targetTag):
		// A plain M3U list of stream addresses has EXTINF tags too, but never a target duration.
		parsed, err := parseMedia(base, lines[1:])
		if err != nil {
			return Playlist{Master: nil, Media: nil}, err
		}

		return Playlist{Master: nil, Media: parsed}, nil
	default:
		return Playlist{Master: nil, Media: nil}, ErrNotHLS
	}
}

// playlistLines splits a playlist into its lines, without line ends, surrounding blanks, a
// byte order mark or blank lines.
//
// Parameters:
//   - body: the playlist text.
//
// Returns:
//   - []string: the lines.
func playlistLines(body []byte) []string {
	var lines []string

	scanner := bufio.NewScanner(bytes.NewReader(body))
	scanner.Buffer(make([]byte, 0, bufio.MaxScanTokenSize), len(body)+1)

	for scanner.Scan() {
		line := strings.TrimSpace(strings.TrimPrefix(scanner.Text(), byteOrderMark))
		if line != "" {
			lines = append(lines, line)
		}
	}

	return lines
}

// hasTag reports whether any line holds tag.
//
// Parameters:
//   - lines: the playlist's lines.
//   - tag: the tag, such as #EXTINF.
//
// Returns:
//   - bool: whether a line starts with the tag.
func hasTag(lines []string, tag string) bool {
	for _, line := range lines {
		name, _ := splitTag(line)
		if name == tag {
			return true
		}
	}

	return false
}

// splitTag splits a tag line at its first colon.
//
// Parameters:
//   - line: the line, such as #EXT-X-TARGETDURATION:6.
//
// Returns:
//   - string: the tag's name, such as #EXT-X-TARGETDURATION.
//   - string: the text after the colon, or "".
//
//nolint:nonamedreturns // Same-type returns need names.
func splitTag(line string) (name, value string) {
	name, value, _ = strings.Cut(line, ":")

	return name, value
}

// resolve resolves a URI line against the playlist's address.
//
// Parameters:
//   - base: the playlist's address.
//   - ref: the URI, absolute or relative.
//
// Returns:
//   - *[url.URL]: the absolute address.
//   - error: [ErrBadPlaylist] for a URI that does not parse or is not http or https.
func resolve(base *url.URL, ref string) (*url.URL, error) {
	parsed, err := url.Parse(ref)
	if err != nil {
		return nil, fmt.Errorf("%w: a URI does not parse", ErrBadPlaylist)
	}

	target := base.ResolveReference(parsed)
	if (target.Scheme != "http" && target.Scheme != "https") || target.Host == "" {
		return nil, fmt.Errorf("%w: a URI is not http or https", ErrBadPlaylist)
	}

	return target, nil
}
