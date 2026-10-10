// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"context"
	"fmt"
	"net/http"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
)

// Thumb downloads an item's thumbnail, such as an album's cover, as the server stores it, read
// whole so it outlives ctx. It asks for the item's own thumb path, which needs no timestamp and
// carries the token in a header like every other call.
//
// Parameters:
//   - ctx: bounds the call.
//   - ratingKey: the item's rating key.
//
// Returns:
//   - httpx.Image: the image, of at most [sources.ArtLimit] bytes.
//   - error: [ErrBadKey] before any request, [ErrNotFound] for an item without a thumbnail,
//     [ErrExpired] for a refused token, or the request failure.
func (s *Server) Thumb(ctx context.Context, ratingKey string) (httpx.Image, error) {
	err := checkKey(ratingKey)
	if err != nil {
		return httpx.Image{}, err
	}

	target := s.base.JoinPath("library", "metadata", ratingKey, "thumb")

	req, err := newRequest(ctx, s.id, http.MethodGet, target, s.token)
	if err != nil {
		return httpx.Image{}, err
	}

	req.Header.Set("Accept", "image/*")

	resp, err := exchange(s.http, req) //nolint:bodyclose // ReadImage closes the body.
	if err != nil {
		return httpx.Image{}, err
	}

	img, err := httpx.ReadImage(resp, sources.ArtLimit)
	if err != nil {
		return httpx.Image{}, fmt.Errorf("%s: %w", target.Path, err)
	}

	return img, nil
}
