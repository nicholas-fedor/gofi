// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/nicholas-fedor/gofi/internal/cause"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/source"
)

var _ source.ArtFetcher = (*Source)(nil)

// Art fetches an episode's own image, or else its podcast's cover art.
//
// Parameters:
//   - ctx: bounds the lookups, the request, and the read.
//   - ref: the cover ref of the episode's queue item, as [podcasts.Library.Image] reads it.
//
// Returns:
//   - [io.ReadCloser]: the image.
//   - string: its media type, such as image/jpeg.
//   - error: [source.ErrNoArt] for a podcast that is gone, a feed without an image, or an address
//     that is gone or leads to no image. Otherwise the failure of a lookup or the redacted one of
//     the request.
func (s *Source) Art(ctx context.Context, ref string) (io.ReadCloser, string, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	address, podcast, err := s.locate.Image(ctx, ref)

	switch {
	case errors.Is(err, podcasts.ErrNoPodcast), err == nil && address == "":
		return nil, "", source.ErrNoArt
	case err != nil:
		return nil, "", fmt.Errorf("fetch podcast art: %w", err)
	default:
	}

	resp, err := s.fileOf(&podcast, address).get(ctx, nil)
	if err != nil {
		status, answered := errors.AsType[*cause.StatusError](err)
		if answered && (status.Code == http.StatusNotFound || status.Code == http.StatusGone) {
			return nil, "", source.ErrNoArt
		}

		return nil, "", fmt.Errorf("fetch podcast art: %w", err)
	}

	defer func() { _ = resp.Body.Close() }()

	image, err := httpx.ReadImage(resp, source.ArtLimit)
	if err != nil {
		return nil, "", fmt.Errorf("%w: %w", source.ErrNoArt, err)
	}

	return io.NopCloser(bytes.NewReader(image.Data)), image.Type, nil
}
