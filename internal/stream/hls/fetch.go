// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package hls

import (
	"context"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/cause"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/stream/hls/playlist"
)

// playlistTypes are the media types servers send HLS playlists with, in lower case. Plain M3U lists
// of stream addresses come with some of them too, and the text alone tells the two apart.
var playlistTypes = []string{
	"application/vnd.apple.mpegurl", "application/x-mpegurl", "audio/mpegurl", "audio/x-mpegurl",
}

// IsPlaylistType reports whether a media type is one servers send HLS playlists with.
//
// Parameters:
//   - contentType: the Content-Type header, with or without parameters.
//
// Returns:
//   - bool: whether the response may be an HLS playlist.
func IsPlaylistType(contentType string) bool {
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return false
	}

	mediaType = strings.ToLower(mediaType)

	return slices.Contains(playlistTypes, mediaType)
}

// fetchMedia loads a variant's media playlist.
//
// Parameters:
//   - target: the playlist's address.
//
// Returns:
//   - *[playlist.Media]: the playlist, whose URIs resolve against the address it came from.
//   - error: [playlist.ErrBadPlaylist] for a master playlist, a parse failure, or the request
//     failure.
func (s *Stream) fetchMedia(target *url.URL) (*playlist.Media, error) {
	ctx, cancel := context.WithTimeout(s.ctx, playlistTimeout)
	defer cancel()

	resp, err := get( //nolint:bodyclose // readPlaylist closes.
		ctx, s.client, target, s.opts.UserAgent, playlist.NewSegment(),
	)
	if err != nil {
		return nil, s.failure("load playlist", err)
	}

	body, err := readPlaylist(resp, playlistTimeout)
	if err != nil {
		return nil, s.failure("load playlist", err)
	}

	parsed, err := playlist.Parse(resp.Request.URL, body)
	if err != nil {
		return nil, err
	}

	if parsed.Media == nil {
		return nil, fmt.Errorf("%w: a variant's playlist is a master playlist", playlist.ErrBadPlaylist)
	}

	return parsed.Media, nil
}

// fragments fetches the initialization section of a playlist of fragmented MP4 segments. The
// section is sent before the first segment read. A playlist without one is left as it is.
//
// Parameters:
//   - list: the media playlist.
//
// Returns:
//   - error: a refusal for a stream opened without [Options.Fragmented] or a live one,
//     [playlist.ErrBadPlaylist] for a section over 1 MiB, or the request failure.
func (s *Stream) fragments(list *playlist.Media) error {
	if list.Init == nil {
		return nil
	}

	if !s.opts.Fragmented || !list.Ended {
		return errFragmentedMP4
	}

	ctx, cancel := context.WithTimeout(s.ctx, playlistTimeout)
	defer cancel()

	resp, err := get(ctx, s.client, list.Init.URI, s.opts.UserAgent, *list.Init)
	if err != nil {
		return s.failure("fetch initialization section", err)
	}

	defer func() { _ = resp.Body.Close() }()

	section, err := io.ReadAll(io.LimitReader(resp.Body, maxInit+1))
	if err != nil {
		return s.failure("fetch initialization section", err)
	}

	if len(section) > maxInit {
		return fmt.Errorf("%w: the initialization section is over %d bytes", playlist.ErrBadPlaylist, maxInit)
	}

	s.init, s.kind = section, containerMP4

	return nil
}

// get sends a GET request for a playlist or a segment, asking for the segment's sub-range when it
// has one.
//
// Parameters:
//   - ctx: bounds the request and the read of its body.
//   - client: sends the request.
//   - target: the address.
//   - userAgent: the User-Agent, or "".
//   - part: the segment whose sub-range to ask for, or a whole one.
//
// Returns:
//   - *[http.Response]: the response, with a 2xx status, whose body the caller closes.
//   - error: the server's refusal for another status, [httpx.ErrNoRanges] for a server that ignores
//     the range, or the request failure.
func get(
	ctx context.Context, client *http.Client, target *url.URL, userAgent string, part playlist.Segment,
) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("request: %w", err)
	}

	if userAgent != "" {
		req.Header.Set("User-Agent", userAgent)
	}

	if part.Length > 0 {
		req.Header.Set("Range", httpx.RangeHeader(part.Offset, part.Offset+part.Length-1))
	}

	resp, err := client.Do(req)
	if err != nil {
		// The address can include a token, and the failure leaves its query string out.
		return nil, fmt.Errorf("request: %w", httpx.Redact(err))
	}

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		_ = resp.Body.Close()

		return nil, fmt.Errorf("%w: %w", errRefused, cause.Status(resp.StatusCode))
	}

	if part.Length > 0 {
		_, err = httpx.Partial(resp, part.Offset)
		if err != nil {
			_ = resp.Body.Close()

			return nil, fmt.Errorf("segment range: %w", err)
		}
	}

	return resp, nil
}

// readPlaylist reads a playlist response whole, up to 2 MiB, and closes its body. The body is
// closed after timeout, so a server that stalls cannot hold the caller.
//
// Parameters:
//   - resp: the response.
//   - timeout: bounds the read.
//
// Returns:
//   - []byte: the playlist text.
//   - error: [playlist.ErrBadPlaylist] for a playlist over the limit, or the read failure.
func readPlaylist(resp *http.Response, timeout time.Duration) ([]byte, error) {
	stop := time.AfterFunc(timeout, func() { _ = resp.Body.Close() })

	defer func() {
		stop.Stop()

		_ = resp.Body.Close()
	}()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxPlaylist+1))
	if err != nil {
		return nil, fmt.Errorf("read playlist: %w", httpx.Redact(err))
	}

	if len(body) > maxPlaylist {
		return nil, fmt.Errorf("%w: the playlist is over %d bytes", playlist.ErrBadPlaylist, maxPlaylist)
	}

	return body, nil
}
