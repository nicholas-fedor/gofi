// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio/codecs"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/stream/readahead"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/stream/seek"
)

// itemFile is an item's original file, read by byte ranges of its static stream.
type itemFile struct {
	// client calls the server.
	client *Client
	// id is the item ID.
	id string
}

// Seeking an item partway through.
const (
	// tickDuration is the length of one of the 100 ns ticks the server counts time in.
	tickDuration = time.Second / ticksPerSecond
	// transcodeContainer is the one format a transcode from an offset asks for, so a file in any
	// other format is transcoded rather than sent as it is from its start.
	transcodeContainer = "mp3"
	// anyType accepts any media type, as a file of any format may come back.
	anyType = "*/*"
)

var (
	_ source.Seeker = (*Source)(nil)
	_ seek.Fetcher  = itemFile{client: nil, id: ""}
)

// FileRange opens part of an item's original file: the static stream with a Range header,
// which the server answers with the bytes asked for.
//
// Parameters:
//   - ctx: bounds the whole stream, so it must outlive the read.
//   - id: the item ID.
//   - first: the first byte.
//   - last: the last byte, or a negative number for the end of the file.
//
// Returns:
//   - *[http.Response]: the response, with a 2xx status, whose body the caller closes.
//   - error: the request failure.
func (c *Client) FileRange(ctx context.Context, id string, first, last int64) (*http.Response, error) {
	query := url.Values{"static": {"true"}, "DeviceId": {c.deviceID}}
	path := "/Audio/" + url.PathEscape(id) + "/stream"

	return c.send(ctx, http.MethodGet, path, query, nil, audioRange(first, last))
}

// StreamAt opens an item's audio transcoded to MP3 from offset, from byte first of that
// transcode to its end. The server starts the transcode at the offset. It sends a file in a
// format the request accepts as it is, from its start. So only items in another format than MP3
// start partway through. A transcode it sends as it goes ignores the Range header and comes
// whole, with status 200.
//
// Parameters:
//   - ctx: bounds the whole stream, so it must outlive the read.
//   - userID: the user playing the item.
//   - id: the item ID.
//   - offset: where the transcode starts.
//   - first: the first byte of the transcode.
//
// Returns:
//   - *[http.Response]: the response, with a 2xx status, whose body the caller closes.
//   - error: the request failure.
func (c *Client) StreamAt(
	ctx context.Context, userID, id string, offset time.Duration, first int64,
) (*http.Response, error) {
	query := c.universalQuery(userID, transcodeContainer)
	query.Set("StartTimeTicks", strconv.FormatInt(int64(offset/tickDuration), 10))

	return c.send(ctx, http.MethodGet, universalPath(id), query, nil, audioRange(first, -1))
}

// OpenAt opens an item partway through. MP3, FLAC and WAV files are read from the byte where
// the offset lies, as they are. Other formats are transcoded to MP3 from the offset.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the item ID.
//   - offset: where to start.
//
// Returns:
//   - *media.Stream: the stream, read ahead, with where it starts.
//   - error: an error wrapping [media.ErrNotSeekable] for a server that sends no byte ranges,
//     [ErrUnknownFormat], or the request failure.
func (s *Source) OpenAt(ctx context.Context, ref string, offset time.Duration) (*media.Stream, error) {
	stream, err := seek.Open(ctx, itemFile{client: s.client, id: ref}, offset)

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

// Fetch reads a byte range of the item's file.
//
// Parameters:
//   - ctx: bounds the read.
//   - first: the first byte.
//   - last: the last byte, or a negative number for the end of the file.
//
// Returns:
//   - *[http.Response]: the response.
//   - error: the request failure.
func (f itemFile) Fetch(ctx context.Context, first, last int64) (*http.Response, error) {
	return f.client.FileRange(ctx, f.id, first, last)
}

// transcodeAt opens an item that is not an MP3 transcoded from offset. A connection that drops
// or sends nothing for 20 seconds asks for the rest of the transcode from the byte it reached. A
// server that cannot send it fails the read.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the item ID.
//   - offset: where to start.
//
// Returns:
//   - *media.Stream: the stream, read ahead.
//   - error: [ErrUnknownFormat], or the request failure.
func (s *Source) transcodeAt(ctx context.Context, ref string, offset time.Duration) (*media.Stream, error) {
	resp, err := s.client.StreamAt(ctx, s.userID, ref, offset, 0)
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
		return s.client.StreamAt(ctx, s.userID, ref, offset, first)
	}
	body := readahead.Open(ctx, resp.Body, readahead.Resume{Refetch: refetch, Start: 0}, readahead.LimitFor(codec))

	return &media.Stream{
		Body: body, Redial: nil, Live: nil, Codec: codec, Path: "",
		Start: offset.Truncate(tickDuration), Length: 0,
	}, nil
}
