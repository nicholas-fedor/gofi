// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// PrimaryImage downloads an item's primary image, such as an album's cover. It reads the image
// whole so it outlives ctx. The token goes in the Authorization header, as on every call.
//
// Parameters:
//   - ctx: bounds the call.
//   - id: the item ID.
//   - size: the largest side in pixels the server scales the image to, or 0 for the stored
//     image.
//
// Returns:
//   - httpx.Image: the image, of at most [source.ArtLimit] bytes.
//   - error: [ErrNotFound] for an item without a primary image, [ErrBadCredentials], or the
//     request failure. An empty ID returns [ErrNotFound] without a request.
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

	img, err := httpx.ReadImage(resp, source.ArtLimit)
	if err != nil {
		return httpx.Image{}, fmt.Errorf("%s: %w", path, err)
	}

	return img, nil
}
