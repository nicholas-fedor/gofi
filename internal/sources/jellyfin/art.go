// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
)

// PrimaryImage downloads an item's primary image, such as an album's cover, read whole so it
// outlives ctx. The token goes in the Authorization header, as on every call.
//
// Parameters:
//   - ctx: bounds the call.
//   - id: the item ID.
//   - size: the largest side in pixels the server scales the image to, or 0 for the stored
//     image.
//
// Returns:
//   - httpx.Image: the image, of at most [sources.ArtLimit] bytes.
//   - error: [ErrNotFound] for an item without a primary image, which sends no request for an
//     empty ID, [ErrBadCredentials], or the request failure.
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
	resp, err := c.send(ctx, http.MethodGet, path, query, nil, http.Header{"Accept": {"image/*"}})
	if err != nil {
		return httpx.Image{}, err
	}

	img, err := httpx.ReadImage(resp, sources.ArtLimit)
	if err != nil {
		return httpx.Image{}, fmt.Errorf("%s: %w", path, err)
	}

	return img, nil
}
