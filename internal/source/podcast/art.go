// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"bytes"
	"context"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/source"
)

var _ source.ArtFetcher = (*Source)(nil)

// Art returns a podcast's cover art from the address its feed gives. The locator finds that
// address. A private feed's cover art is fetched as its audio is.
//
// Parameters:
//   - ctx: bounds finding the address, the request and the read.
//   - album: the podcast's ref.
//
// Returns:
//   - [io.ReadCloser]: the image.
//   - string: the media type the host gave it, or "".
//   - error: [source.ErrNoArt] for a podcast without cover art, or the lookup or fetch failure.
func (s *Source) Art(ctx context.Context, album string) (io.ReadCloser, string, error) {
	id, err := podcasts.ParseRef(album)
	if err != nil {
		return nil, "", fmt.Errorf("podcast art: %w", err)
	}

	podcast, err := podcasts.Get(ctx, s.db, id)
	if err != nil {
		return nil, "", fmt.Errorf("podcast art: %w", err)
	}

	address, err := s.locate.Image(ctx, &podcast)
	if err != nil {
		return nil, "", fmt.Errorf("podcast art: %w", err)
	}

	if address == "" {
		return nil, "", source.ErrNoArt
	}

	file := enclosure{client: s.http, redact: httpx.Redact, address: address, origin: podcast.FeedURL}
	if podcast.Private {
		file = s.privateFile(address, podcast.FeedURL)
	}

	resp, err := file.get(ctx, nil) //nolint:bodyclose // ReadImage closes it.
	if err != nil {
		return nil, "", fmt.Errorf("podcast art: %w", err)
	}

	image, err := httpx.ReadImage(resp, source.ArtLimit)
	if err != nil {
		return nil, "", fmt.Errorf("podcast art: %w", err)
	}

	return io.NopCloser(bytes.NewReader(image.Data)), image.Type, nil
}
