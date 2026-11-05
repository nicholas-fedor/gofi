// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio/codecs"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/stream/readahead"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/stream/seek"
)

// songFile is a song's original file, read by byte ranges of its raw stream.
type songFile struct {
	// client calls the server.
	client *Client
	// id is the song ID.
	id string
}

// offsetSupport records whether the server starts a transcode partway through, once asked.
type offsetSupport struct {
	// mu guards known and ok.
	mu sync.Mutex
	// known reports whether the server was asked.
	known bool
	// ok reports whether the server starts a transcode partway through.
	ok bool
}

// Seeking a song partway through.
const (
	// transcodeOffset names the OpenSubsonic extension of a stream call that starts a transcode
	// at its timeOffset.
	transcodeOffset = "transcodeOffset"
	// transcodeFormat is the format a song is transcoded to when it starts partway through.
	transcodeFormat = "mp3"
	// transcodeKbps is the bitrate of such a transcode.
	transcodeKbps = "320"
)

var (
	_ source.Seeker = (*Source)(nil)
	_ seek.Fetcher  = songFile{client: nil, id: ""}
)

// Extensions lists the OpenSubsonic extensions the server supports.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - []string: the extensions' names.
//   - error: an [*APIError] from a server without the OpenSubsonic extensions, or the call
//     failure.
func (c *Client) Extensions(ctx context.Context) ([]string, error) {
	resp, err := c.call(ctx, "getOpenSubsonicExtensions", nil)
	if err != nil {
		return nil, err
	}

	names := make([]string, 0, len(resp.Extensions))
	for _, ext := range resp.Extensions {
		names = append(names, ext.Name)
	}

	return names, nil
}

// FileRange opens part of a song's original file: the raw stream with a Range header, which
// Navidrome answers with the bytes asked for.
//
// Parameters:
//   - ctx: bounds the whole stream, so it must outlive the read.
//   - id: the song ID.
//   - first: the first byte.
//   - last: the last byte, or a negative number for the end of the file.
//
// Returns:
//   - *[http.Response]: the response, 200 or 206, whose body the caller closes.
//   - error: an [*APIError] when the server answered with an error, [ErrBadCredentials] for
//     HTTP 401, [ErrBadResponse], or the request failure.
func (c *Client) FileRange(ctx context.Context, id string, first, last int64) (*http.Response, error) {
	return c.streamRange(ctx, url.Values{"id": {id}, "format": {"raw"}}, first, last)
}

// StreamAt opens a song's audio transcoded to MP3 from offset whole seconds in, from byte first
// of that transcode to its end. A server with the transcodeOffset extension starts the
// transcode there. A server sends a song in the format asked for as it is, from its start. So
// only songs in another format start partway through. A server transcoding as it sends ignores
// the Range header and sends the whole transcode with status 200, as Navidrome does.
// One serving a finished transcode from its cache sends the bytes asked for.
//
// Parameters:
//   - ctx: bounds the whole stream, so it must outlive the read.
//   - id: the song ID.
//   - seconds: where the transcode starts, in whole seconds.
//   - first: the first byte of the transcode.
//
// Returns:
//   - *[http.Response]: the response, 200 or 206, whose body the caller closes.
//   - error: an [*APIError] when the server answered with an error, [ErrBadCredentials] for
//     HTTP 401, [ErrBadResponse], or the request failure.
func (c *Client) StreamAt(ctx context.Context, id string, seconds, first int64) (*http.Response, error) {
	params := url.Values{
		"id": {id}, "format": {transcodeFormat}, "maxBitRate": {transcodeKbps},
		"timeOffset": {strconv.FormatInt(seconds, 10)},
	}

	return c.streamRange(ctx, params, first, -1)
}

// OpenAt opens a song partway through. MP3, FLAC and WAV files are read from the byte where the
// offset lies, as they are. Other formats are transcoded to MP3 from the offset by a server that
// starts transcodes partway through, which Navidrome does.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the song ID.
//   - offset: where to start.
//
// Returns:
//   - *media.Stream: the stream, read ahead, with where it starts.
//   - error: an error wrapping [media.ErrNotSeekable] for a song the server cannot start
//     partway through, or the request failure.
func (s *Source) OpenAt(ctx context.Context, ref string, offset time.Duration) (*media.Stream, error) {
	stream, err := seek.Open(ctx, songFile{client: s.client, id: ref}, offset)

	switch {
	case err == nil:
		return stream, nil
	case errors.Is(err, seek.ErrUnspliceable):
		return s.transcodeAt(ctx, ref, offset)
	case errors.Is(err, httpx.ErrNoRanges):
		return nil, fmt.Errorf("%w: %w", media.ErrNotSeekable, err)
	default:
		return nil, fmt.Errorf("open at %s: %w", offset, err)
	}
}

// Fetch reads a byte range of the song's file.
//
// Parameters:
//   - ctx: bounds the read.
//   - first: the first byte.
//   - last: the last byte, or a negative number for the end of the file.
//
// Returns:
//   - *[http.Response]: the response.
//   - error: the request failure.
func (f songFile) Fetch(ctx context.Context, first, last int64) (*http.Response, error) {
	return f.client.FileRange(ctx, f.id, first, last)
}

// startsTranscodes reports whether the server starts a transcode partway through, asking it
// once.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - bool: whether it does.
//   - error: the call failure, other than a server that has no extensions to list.
func (s *Source) startsTranscodes(ctx context.Context) (bool, error) {
	s.offsets.mu.Lock()

	known, ok := s.offsets.known, s.offsets.ok
	s.offsets.mu.Unlock()

	if known {
		return ok, nil
	}

	names, err := s.client.Extensions(ctx)

	var apiErr *APIError

	switch {
	case errors.As(err, &apiErr):
		// A server that is not OpenSubsonic has no such extension.
	case err != nil:
		return false, err
	default:
		ok = slices.Contains(names, transcodeOffset)
	}

	s.offsets.mu.Lock()

	s.offsets.known, s.offsets.ok = true, ok
	s.offsets.mu.Unlock()

	return ok, nil
}

// streamRange sends a stream call with a Range header from byte first to byte last.
//
// Parameters:
//   - ctx: bounds the whole stream, so it must outlive the read.
//   - params: the stream call's parameters.
//   - first: the first byte.
//   - last: the last byte, or a negative number for the end of the stream.
//
// Returns:
//   - *[http.Response]: the response, 200 or 206, whose body the caller closes.
//   - error: an [*APIError] when the server answered with an error, [ErrBadCredentials] for
//     HTTP 401, [ErrBadResponse], or the request failure.
func (c *Client) streamRange(ctx context.Context, params url.Values, first, last int64) (*http.Response, error) {
	header := http.Header{"Range": {httpx.RangeHeader(first, last)}}

	resp, err := c.sendWith(ctx, "stream", params, header)
	if err != nil {
		return nil, err
	}

	switch {
	case resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent:
		return nil, statusFailure(resp, "stream")
	case errorBody(resp.Header.Get("Content-Type")):
		return nil, failure(resp.Body, "stream")
	default:
		return resp, nil
	}
}

// transcodeAt opens a song that is not an MP3 transcoded from the whole second at or before
// offset. The caller drops what lies before the offset. A connection that drops or sends
// nothing for 20 seconds asks for the rest of the transcode from the byte it reached. A server
// that cannot send it fails the read.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the song ID.
//   - offset: where to start.
//
// Returns:
//   - *media.Stream: the stream, read ahead.
//   - error: an error wrapping [media.ErrNotSeekable] for a server that cannot,
//     [ErrUnknownFormat], or the request failure.
func (s *Source) transcodeAt(ctx context.Context, ref string, offset time.Duration) (*media.Stream, error) {
	ok, err := s.startsTranscodes(ctx)
	if err != nil {
		return nil, err
	}

	if !ok {
		return nil, fmt.Errorf("%w: the server cannot start this song partway through", media.ErrNotSeekable)
	}

	seconds := int64(offset / time.Second)

	resp, err := s.client.StreamAt(ctx, ref, seconds, 0)
	if err != nil {
		return nil, err
	}

	contentType := resp.Header.Get("Content-Type")

	codec := codecs.ForMIME(contentType)
	if codec == media.CodecUnknown {
		_ = resp.Body.Close()

		return nil, fmt.Errorf("%w: %q", ErrUnknownFormat, contentType)
	}

	refetch := func(ctx context.Context, first int64) (*http.Response, error) {
		return s.client.StreamAt(ctx, ref, seconds, first)
	}
	body := readahead.Open(ctx, resp.Body, readahead.Resume{Refetch: refetch, Start: 0}, readahead.LimitFor(codec))

	return &media.Stream{
		Body: body, Redial: nil, Live: nil, Codec: codec, Path: "",
		Start: time.Duration(seconds) * time.Second, Length: 0,
	}, nil
}
