// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// coverArtMethod is the API method that sends cover art.
const coverArtMethod = "getCoverArt"

// CoverArt downloads the cover art of a song, an album or an artist. The Subsonic API accepts
// their IDs as the cover art ID. It reads the image whole so it outlives ctx.
//
// Parameters:
//   - ctx: bounds the call.
//   - id: the ID of the album, song or artist.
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
