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

	"github.com/nicholas-fedor/gofi/internal/build"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// artLinks remembers which station named each art link its stream sent, the latest 64 of them.
type artLinks struct {
	// station holds the stream URL of the station that named each link, by link.
	station map[string]string
	// order lists the links, the oldest first.
	order []string
	// mu guards station and order.
	mu sync.Mutex
}

// keptLinks is the most art links a source remembers.
const keptLinks = 64

// Art fetches the art a station named in its stream with what is on air, such as the album's
// cover or the station's logo. It reaches the user's own network only when the station that
// named the link is on it, as the station's stream does.
//
// Parameters:
//   - ctx: bounds the request and the read.
//   - link: the art link, as [audio.OnAir] carries it.
//
// Returns:
//   - [io.ReadCloser]: the image.
//   - string: its media type, such as image/jpeg.
//   - error: [source.ErrNoArt] for a link no station named since gofi started, one that is gone,
//     or one that leads to no image, or the request's redacted failure.
func (s *Source) Art(ctx context.Context, link string) (io.ReadCloser, string, error) {
	station, ok := s.links.namedBy(link)
	if !ok {
		return nil, "", source.ErrNoArt
	}

	ctx, cancel := context.WithTimeout(httpx.WithOrigin(ctx, station), httpx.APITimeout)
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

		return nil, "", fmt.Errorf("fetch station art: %w: HTTP %d", errStation, resp.StatusCode)
	}

	// A link that leads to a page, an empty answer or an image too large has no art to show,
	// so the art cache asks for it no more.
	image, err := httpx.ReadImage(resp, source.ArtLimit)
	if err != nil {
		return nil, "", fmt.Errorf("%w: %w", source.ErrNoArt, err)
	}

	return io.NopCloser(bytes.NewReader(image.Data)), image.Type, nil
}

// name remembers that a station named an art link. The oldest link goes once 64 are kept.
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

// namedBy returns the station that named an art link.
//
// Parameters:
//   - link: the art link.
//
// Returns:
//   - string: the station's stream URL.
//   - bool: whether a station named the link.
func (l *artLinks) namedBy(link string) (string, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()

	station, ok := l.station[link]

	return station, ok
}
