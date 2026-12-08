// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Seeking an item partway through.
const (
	// TickDuration is the length of one tick, the 100 nanoseconds the server counts time in.
	TickDuration = time.Second / ticksPerSecond
	// transcodeContainer is the one format a request for a transcode from an offset accepts, so a
	// file in any other format is transcoded rather than sent as it is from its start.
	transcodeContainer = "mp3"
	// anyType accepts any media type, as a file of any format may come back.
	anyType = "*/*"
)

// FileRange opens part of an item's original file. It requests the static stream with a Range
// header, and the server returns those bytes.
//
// Parameters:
//   - ctx: bounds the whole stream, so it must last as long as the read.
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
// format the request accepts as it is, from its start. That format is MP3 alone, and an item in
// any other format starts partway through. A transcode it sends as it goes ignores the Range
// header and comes whole, with status 200.
//
// Parameters:
//   - ctx: bounds the whole stream, so it must last as long as the read.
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
	query.Set("StartTimeTicks", strconv.FormatInt(int64(offset/TickDuration), 10))

	return c.send(ctx, http.MethodGet, universalPath(id), query, nil, audioRange(first, -1))
}

// PrimaryImage downloads an item's primary image, such as an album's cover. It reads the image
// whole, which the caller can use after the context ends. The token goes in the Authorization
// header, as on every call.
//
// Parameters:
//   - ctx: bounds the call.
//   - id: the item ID.
//   - size: the largest side in pixels the server scales the image to, or 0 for the stored
//     image.
//
// Returns:
//   - httpx.Image: the image, of at most [source.ArtLimit] bytes.
//   - error: [ErrNotFound] for an item without a primary image, a refusal of the credentials, or
//     the request failure. An empty ID returns [ErrNotFound] without a request.
func (c *Client) PrimaryImage(ctx context.Context, id string, size int) (httpx.Image, error) {
	if id == "" {
		return httpx.Image{}, fmt.Errorf("primary image: %w", ErrNotFound)
	}

	path := "/Items/" + url.PathEscape(id) + "/Images/Primary"
	query := url.Values{}

	if size > 0 {
		query.Set("maxWidth", strconv.Itoa(size))
		query.Set("maxHeight", strconv.Itoa(size))
	}

	//nolint:bodyclose // ReadImage closes the body.
	resp, err := c.send(ctx, http.MethodGet, path, query, nil, http.Header{headerAccept: {"image/*"}})
	if err != nil {
		return httpx.Image{}, err
	}

	img, err := httpx.ReadImage(resp, source.ArtLimit)
	if err != nil {
		return httpx.Image{}, fmt.Errorf("%s: %w", path, err)
	}

	return img, nil
}
