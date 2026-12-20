// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"slices"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/cause"

	"github.com/nicholas-fedor/gofi/internal/build"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// artLinks remembers which station's stream sent each art link, the latest 64 of them.
type artLinks struct {
	// station maps each link to the stream URL of the station that sent it.
	station map[string]string
	// order lists the links, the oldest first.
	order []string
	// mu guards station and order.
	mu sync.Mutex
}

// keptLinks is the most art links a source remembers.
const keptLinks = 64

// Art fetches the art of a station: what its stream named with what is on air, such as the
// album's cover, or its logo. A link a stream sent is fetched from the user's own network only
// when that station is on it, as the station's stream is. Any other link, such as a logo
// radio-browser.info lists, is never fetched from that network.
//
// Parameters:
//   - ctx: bounds the request and the read.
//   - link: the art link, as an [audio.OnAir] or a station's logo gives it.
//
// Returns:
//   - [io.ReadCloser]: the image.
//   - string: its media type, such as image/jpeg.
//   - error: [source.ErrNoArt] for a link that is gone or that leads to no image, or the
//     request's redacted failure.
func (s *Source) Art(ctx context.Context, link string) (io.ReadCloser, string, error) {
	guarded := httpx.WithPublicOrigin(ctx)
	if station, ok := s.links.namedBy(link); ok {
		guarded = httpx.WithOrigin(ctx, station)
	}

	ctx, cancel := context.WithTimeout(guarded, httpx.APITimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, http.NoBody)
	if err != nil {
		return nil, "", fmt.Errorf("fetch station art: %w", httpx.Redact(err))
	}

	req.Header.Set("User-Agent", build.UserAgent())

	resp, err := s.http.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("fetch station art: %w", httpx.Redact(err))
	}

	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()

		if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
			return nil, "", source.ErrNoArt
		}

		return nil, "", fmt.Errorf("fetch station art: %w: %w", errStation, cause.Status(resp.StatusCode))
	}

	// A link that leads to a page, an empty answer or an image too large has no art to show.
	// With this error the art cache does not request the link again.
	image, err := httpx.ReadImage(resp, source.ArtLimit)
	if err != nil {
		return nil, "", fmt.Errorf("%w: %w", source.ErrNoArt, err)
	}

	return io.NopCloser(bytes.NewReader(image.Data)), image.Type, nil
}

// name remembers the station whose stream sent an art link. The oldest link goes once 64 are kept.
//
// Parameters:
//   - link: the art link, or "" for none, which changes nothing.
//   - station: the station's stream URL.
func (l *artLinks) name(link, station string) {
	if link == "" {
		return
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	if _, known := l.station[link]; !known {
		l.order = append(l.order, link)
	}

	l.station[link] = station

	if len(l.order) > keptLinks {
		delete(l.station, l.order[0])

		l.order = slices.Delete(l.order, 0, 1)
	}
}

// namedBy returns the station whose stream sent an art link.
//
// Parameters:
//   - link: the art link.
//
// Returns:
//   - string: the station's stream URL.
//   - bool: whether the source remembers a station for the link.
func (l *artLinks) namedBy(link string) (string, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()

	station, ok := l.station[link]

	return station, ok
}
