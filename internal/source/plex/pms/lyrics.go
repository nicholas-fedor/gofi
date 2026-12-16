// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package pms

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/httpx"
)

// The text of a lyrics stream.
const (
	// maxLyrics is the most of a lyrics stream a fetch reads. Lyrics run to a few kilobytes.
	maxLyrics = 1 << 20
	// plainExtension is the extension a lyrics stream is fetched with when its codec is empty or
	// cannot go in a path.
	plainExtension = "txt"
)

// LyricStream returns the first lyrics stream of a track's files, which the server lists in the
// track's own metadata.
//
// Returns:
//   - Stream: the stream.
//   - bool: whether the track has lyrics.
func (m *Metadata) LyricStream() (Stream, bool) {
	for _, encoding := range m.Media {
		for _, part := range encoding.Part {
			for _, stream := range part.Stream {
				if stream.StreamType == streamLyrics {
					return stream, true
				}
			}
		}
	}

	return Stream{}, false
}

// LyricsText fetches the text of a lyrics stream, up to 1 MiB of it, from
// /library/streams/<id>.<ext>, where the extension is the stream's codec, such as "lrc". The
// text is LRC or plain lyrics.
//
// Parameters:
//   - ctx: bounds the request and the read.
//   - stream: the lyrics stream, as [Metadata.LyricStream] returns it.
//
// Returns:
//   - string: the text.
//   - error: [ErrNotFound] for a stream the server does not have or that holds nothing,
//     [ErrExpired] for a refused token, or the request or read failure.
func (s *MediaServer) LyricsText(ctx context.Context, stream Stream) (string, error) {
	ext := stream.Codec
	if ext == "" || !alphanumeric(ext) {
		ext = plainExtension
	}

	target := s.base.JoinPath("library", "streams", url.PathEscape(strconv.Itoa(stream.ID)+"."+ext))

	req, err := newRequest(ctx, s.id, http.MethodGet, target, s.token)
	if err != nil {
		return "", err
	}

	req.Header.Set("Accept", "text/plain, */*")

	resp, err := exchange(s.http, req)
	if err != nil {
		return "", err
	}

	defer func() { _ = resp.Body.Close() }()

	text, err := io.ReadAll(io.LimitReader(resp.Body, maxLyrics))
	if err != nil {
		return "", fmt.Errorf("%s: %w", target.Path, httpx.Redact(err))
	}

	return string(text), nil
}

// alphanumeric reports whether text holds ASCII letters and digits alone.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - bool: whether it does.
func alphanumeric(text string) bool {
	for _, r := range text {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
			return false
		}
	}

	return true
}
