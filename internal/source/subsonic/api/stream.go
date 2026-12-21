// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// The transcode a song starts partway through.
const (
	// transcodeFormat is the format a song is transcoded to when it starts partway through.
	transcodeFormat = "mp3"
	// transcodeKbps is the bitrate of such a transcode.
	transcodeKbps = "320"
)

// coverArtMethod is the API method that sends cover art.
const coverArtMethod = "getCoverArt"

// Extensions lists the OpenSubsonic extensions the server supports.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - []string: the extensions' names.
//   - error: an [*APIError] from a server that lacks the OpenSubsonic extensions, or the call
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

// FileRange opens part of a song's original file, through the raw stream with a Range header, which
// Navidrome serves the requested bytes for.
//
// Parameters:
//   - ctx: bounds the whole stream, and must not end before the read does.
//   - id: the song ID.
//   - first: the first byte.
//   - last: the last byte, or a negative number for the end of the file.
//
// Returns:
//   - *[http.Response]: the response, 200 or 206, whose body the caller closes.
//   - error: an [*APIError] when the server answered with an error, a refusal of the credentials
//     for HTTP 401, a failure for an answer that is not Subsonic's, or the request failure.
func (c *Client) FileRange(ctx context.Context, id string, first, last int64) (*http.Response, error) {
	return c.streamRange(ctx, url.Values{"id": {id}, "format": {"raw"}}, first, last)
}

// StreamAt opens a song's audio transcoded to MP3 from offset whole seconds in, from byte first of
// that transcode to its end.
//
// A server with the transcodeOffset extension starts the transcode there. A server sends a song in
// the format asked for as it is, from its start. Only songs in another format start partway
// through.
//
// A server transcoding as it sends ignores the Range header and sends the whole transcode with
// status 200. One serving a finished transcode from its cache sends the bytes asked for.
//
// Parameters:
//   - ctx: bounds the whole stream, and must not end before the read does.
//   - id: the song ID.
//   - seconds: where the transcode starts, in whole seconds.
//   - first: the first byte of the transcode.
//
// Returns:
//   - *[http.Response]: the response, 200 or 206, whose body the caller closes.
//   - error: an [*APIError] when the server answered with an error, a refusal of the credentials
//     for HTTP 401, a failure for an answer that is not Subsonic's, or the request failure.
func (c *Client) StreamAt(ctx context.Context, id string, seconds, first int64) (*http.Response, error) {
	params := url.Values{
		"id": {id}, "format": {transcodeFormat}, "maxBitRate": {transcodeKbps},
		"timeOffset": {strconv.FormatInt(seconds, 10)},
	}

	return c.streamRange(ctx, params, first, -1)
}

// streamRange sends a stream call with a Range header from byte first to byte last.
//
// Parameters:
//   - ctx: bounds the whole stream, and must not end before the read does.
//   - params: the stream call's parameters.
//   - first: the first byte.
//   - last: the last byte, or a negative number for the end of the stream.
//
// Returns:
//   - *[http.Response]: the response, 200 or 206, whose body the caller closes.
//   - error: an [*APIError] when the server answered with an error, a refusal of the credentials
//     for HTTP 401, a failure for an answer that is not Subsonic's, or the request failure.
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

// CoverArt downloads the cover art of a song, an album, or an artist. The Subsonic API accepts
// their IDs as the cover art ID. It reads the image whole, and the image can be used after the
// context ends.
//
// Parameters:
//   - ctx: bounds the call.
//   - id: the ID of the album, song, or artist.
//   - size: the side in pixels to scale the image to, or 0 for the stored image.
//
// Returns:
//   - httpx.Image: the image, of at most [source.ArtLimit] bytes.
//   - error: [ErrNotFound] when the server has no cover art for id, an [*APIError] for another
//     error the server reported, or the request failure.
func (c *Client) CoverArt(ctx context.Context, id string, size int) (httpx.Image, error) {
	params := url.Values{"id": {id}}

	if size > 0 {
		params.Set("size", strconv.Itoa(size))
	}

	resp, err := c.send(ctx, coverArtMethod, params)
	if err != nil {
		return httpx.Image{}, err
	}

	switch {
	case resp.StatusCode == http.StatusNotFound:
		_ = resp.Body.Close()

		return httpx.Image{}, fmt.Errorf("%s: %w", coverArtMethod, ErrNotFound)
	case resp.StatusCode != http.StatusOK:
		return httpx.Image{}, statusFailure(resp, coverArtMethod)
	case errorBody(resp.Header.Get("Content-Type")):
		// A server reports a missing image as an error body sent with status 200.
		return httpx.Image{}, failure(resp.Body, coverArtMethod)
	default:
		img, readErr := httpx.ReadImage(resp, source.ArtLimit)
		if readErr != nil {
			return httpx.Image{}, fmt.Errorf("%s: %w", coverArtMethod, readErr)
		}

		return img, nil
	}
}
