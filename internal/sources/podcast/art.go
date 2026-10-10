// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"bytes"
	"context"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/podcasts"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
)

var _ sources.ArtFetcher = (*Source)(nil)

// Art returns a podcast's cover art, from the address its feed gives.
//
// Parameters:
//   - ctx: bounds the request and the read.
//   - album: the podcast's ref.
//
// Returns:
//   - [io.ReadCloser]: the image.
//   - string: the media type the host gave it, or "".
//   - error: [sources.ErrNoArt] for a podcast without cover art, or the lookup or fetch failure.
func (s *Source) Art(ctx context.Context, album string) (io.ReadCloser, string, error) {
	id, err := podcasts.ParseRef(album)
	if err != nil {
		return nil, "", fmt.Errorf("podcast art: %w", err)
	}

	podcast, err := podcasts.Get(ctx, s.db, id)
	if err != nil {
		return nil, "", fmt.Errorf("podcast art: %w", err)
	}

	if podcast.ImageURL == "" {
		return nil, "", sources.ErrNoArt
	}

	resp, err := get(ctx, s.http, podcast.ImageURL, nil) //nolint:bodyclose // ReadImage closes it.
	if err != nil {
		return nil, "", fmt.Errorf("podcast art: %w", err)
	}

	image, err := httpx.ReadImage(resp, sources.ArtLimit)
	if err != nil {
		return nil, "", fmt.Errorf("podcast art: %w", err)
	}

	return io.NopCloser(bytes.NewReader(image.Data)), image.Type, nil
}
