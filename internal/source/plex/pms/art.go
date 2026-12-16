// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package pms

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// anyKey stands for a segment of digits, such as a rating key or a version, in the forms of the
// server paths [MediaServer.Image] accepts.
const anyKey = "{key}"

// Thumb downloads an item's thumbnail, such as an album's cover, as the server stores it. It
// reads the whole image before it returns, and the image is usable after the context ends. It
// requests the item's own thumb path, which needs no timestamp. The token goes in a header like
// every other call.
//
// Parameters:
//   - ctx: bounds the call.
//   - ratingKey: the item's rating key.
//
// Returns:
//   - httpx.Image: the image, of at most [source.ArtLimit] bytes.
//   - error: an error before any request for a key that is not all digits, [ErrNotFound] for an
//     item without a thumbnail, [ErrExpired] for a refused token, or the request failure.
func (s *MediaServer) Thumb(ctx context.Context, ratingKey string) (httpx.Image, error) {
	err := checkKey(ratingKey)
	if err != nil {
		return httpx.Image{}, err
	}

	return s.download(ctx, s.base.JoinPath("library", "metadata", url.PathEscape(ratingKey), "thumb"))
}

// Image downloads the image at a server path a listing gave, such as a playlist's composite
// /playlists/12/composite/1700000000 or its poster /library/metadata/12/thumb/1700000000. It
// reads the whole image before it returns, and the image is usable after the context ends. Only
// three forms are accepted: /playlists/<key>/composite/<version>,
// /library/metadata/<key>/thumb/<version> and /library/metadata/<key>/composite/<version>, where
// the key and the version are digits. With that limit, a listing's path cannot make gofi request
// anything else on the server. The token goes in a header like every other call.
//
// Parameters:
//   - ctx: bounds the call.
//   - path: the image's server path, as [Metadata.Composite] or [Metadata.Thumb] gives it.
//
// Returns:
//   - httpx.Image: the image, of at most [source.ArtLimit] bytes.
//   - error: an error before any request for a path in none of the three forms, [ErrNotFound]
//     for an image the server does not have, [ErrExpired] for a refused token, or the request
//     failure.
func (s *MediaServer) Image(ctx context.Context, path string) (httpx.Image, error) {
	segments, err := imageSegments(path)
	if err != nil {
		return httpx.Image{}, err
	}

	//nolint:gosec // The segments are one of three forms whose key and version are checked as digits.
	return s.download(ctx, s.base.JoinPath(segments...))
}

// download downloads the image at target.
//
// Parameters:
//   - ctx: bounds the call.
//   - target: the image's URL on the server.
//
// Returns:
//   - httpx.Image: the image, of at most [source.ArtLimit] bytes.
//   - error: [ErrNotFound] for an image the server does not have, [ErrExpired] for a refused
//     token, or the request failure.
func (s *MediaServer) download(ctx context.Context, target *url.URL) (httpx.Image, error) {
	req, err := newRequest(ctx, s.id, http.MethodGet, target, s.token)
	if err != nil {
		return httpx.Image{}, err
	}

	req.Header.Set("Accept", "image/*")

	resp, err := exchange(s.http, req) //nolint:bodyclose // ReadImage closes the body.
	if err != nil {
		return httpx.Image{}, err
	}

	img, err := httpx.ReadImage(resp, source.ArtLimit)
	if err != nil {
		return httpx.Image{}, fmt.Errorf("%s: %w", target.Path, err)
	}

	return img, nil
}

// imageSegments splits an image's server path into its segments, when it is one of the forms
// [MediaServer.Image] accepts. The forms are /playlists/<key>/composite/<version>,
// /library/metadata/<key>/thumb/<version> and /library/metadata/<key>/composite/<version>. The
// key and the version are digits.
//
// Parameters:
//   - path: the image's server path.
//
// Returns:
//   - []string: the segments.
//   - error: an error for any other path.
func imageSegments(path string) ([]string, error) {
	segments := strings.Split(strings.TrimPrefix(path, "/"), "/")
	forms := [][]string{
		{"playlists", anyKey, "composite", anyKey},
		{"library", "metadata", anyKey, "thumb", anyKey},
		{"library", "metadata", anyKey, "composite", anyKey},
	}

	if !slices.ContainsFunc(forms, func(form []string) bool { return slices.EqualFunc(segments, form, fits) }) {
		return nil, fmt.Errorf("image %q: %w", path, errBadKey)
	}

	return segments, nil
}

// fits reports whether one segment of a server path is the one a form of path asks for: the
// same text, or digits where the form stands for a key or a version.
//
// Parameters:
//   - segment: the segment of the path.
//   - want: the segment of the form.
//
// Returns:
//   - bool: whether the segment fits.
func fits(segment, want string) bool {
	if want == anyKey {
		return checkKey(segment) == nil
	}

	return segment == want
}
