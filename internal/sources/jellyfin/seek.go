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

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/splice"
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
	_ sources.Seeker = (*Source)(nil)
	_ splice.Fetcher = itemFile{client: nil, id: ""}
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
	header := http.Header{"Accept": {anyType}, "Range": {httpx.RangeHeader(first, last)}}
	path := "/Audio/" + url.PathEscape(id) + "/stream"

	return c.send(ctx, http.MethodGet, path, query, nil, header)
}

// StreamAt opens an item's audio transcoded to MP3 from offset, which the server starts there.
// The server sends a file in a format the request accepts as it is, from its start, so only
// items in another format than MP3 start partway through.
//
// Parameters:
//   - ctx: bounds the whole stream, so it must outlive the read.
//   - userID: the user playing the item.
//   - id: the item ID.
//   - offset: where the transcode starts.
//
// Returns:
//   - *Stream: the stream, which the caller closes.
//   - error: the request failure.
func (c *Client) StreamAt(ctx context.Context, userID, id string, offset time.Duration) (*Stream, error) {
	query := url.Values{
		"UserId":               {userID},
		"DeviceId":             {c.deviceID},
		"Container":            {transcodeContainer},
		"TranscodingContainer": {transcodeContainer},
		"TranscodingProtocol":  {"http"},
		"AudioCodec":           {transcodeContainer},
		"MaxStreamingBitrate":  {"320000"},
		"StartTimeTicks":       {strconv.FormatInt(int64(offset/tickDuration), 10)},
	}

	path := "/Audio/" + url.PathEscape(id) + "/universal"

	resp, err := c.do(ctx, http.MethodGet, path, query, nil) //nolint:bodyclose // The caller closes the stream.
	if err != nil {
		return nil, err
	}

	return &Stream{Body: resp.Body, ContentType: resp.Header.Get("Content-Type")}, nil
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
//   - *sources.Stream: the stream, read ahead, with where it starts.
//   - error: an error wrapping [audio.ErrNotSeekable] for a server that sends no byte ranges,
//     [ErrUnknownFormat], or the request failure.
func (s *Source) OpenAt(ctx context.Context, ref string, offset time.Duration) (*sources.Stream, error) {
	stream, err := splice.Open(ctx, itemFile{client: s.client, id: ref}, offset)

	switch {
	case err == nil:
		return stream, nil
	case errors.Is(err, splice.ErrUnspliceable):
		return s.transcodeAt(ctx, ref, offset)
	case errors.Is(err, httpx.ErrNoRanges):
		return nil, fmt.Errorf("%w: %w", audio.ErrNotSeekable, err)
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

// transcodeAt opens an item that is not an MP3 transcoded from offset.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the item ID.
//   - offset: where to start.
//
// Returns:
//   - *sources.Stream: the stream, read ahead.
//   - error: [ErrUnknownFormat], or the request failure.
func (s *Source) transcodeAt(ctx context.Context, ref string, offset time.Duration) (*sources.Stream, error) {
	stream, err := s.client.StreamAt(ctx, s.userID, ref, offset)
	if err != nil {
		return nil, err
	}

	codec := codecs.ForMIME(stream.ContentType)
	if codec == media.CodecUnknown {
		_ = stream.Body.Close()

		return nil, fmt.Errorf("%w: %q", ErrUnknownFormat, stream.ContentType)
	}

	return &sources.Stream{
		Body: readahead.New(stream.Body, 0), Redial: nil, Name: ref + codecs.Extension(codec),
		Start: offset.Truncate(tickDuration), Length: 0,
	}, nil
}
