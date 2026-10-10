// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
)

// thumbs remembers the thumbnail to show for each video and playlist the source listed, so its
// art comes from the image yt-dlp named. It holds only the latest [thumbLimit] refs, and lives
// in memory alone.
type thumbs struct {
	// urls maps a ref to its thumbnail.
	urls map[string]string
	// order lists the refs in urls, the oldest first.
	order []string
	// mu guards urls and order.
	mu sync.Mutex
}

// Thumbnails.
const (
	// thumbLimit is how many refs' thumbnails are remembered.
	thumbLimit = 2048
	// videoThumb is the thumbnail every video has, 480 by 360, for a video gofi has not listed
	// since it started, such as one in a restored queue.
	videoThumb = "https://i.ytimg.com/vi/%s/hqdefault.jpg"
)

// Art fetches the thumbnail of a video or a playlist: the one the listing named, square when
// it has one, such as a YouTube Music song's cover, and the largest otherwise. A video the
// source has not listed since gofi started shows its standard thumbnail.
//
// Parameters:
//   - ctx: bounds the request.
//   - album: the video or playlist ID, as a track's AlbumRef or a playlist's Ref names it.
//
// Returns:
//   - [io.ReadCloser]: the image.
//   - string: its media type, such as image/jpeg.
//   - error: [sources.ErrNoArt] for a playlist without a thumbnail, or the request failure.
func (s *Source) Art(ctx context.Context, album string) (io.ReadCloser, string, error) {
	target := s.thumbs.get(album)
	if target == "" && videoID.MatchString(album) {
		target = fmt.Sprintf(videoThumb, album)
	}

	if target == "" {
		return nil, "", sources.ErrNoArt
	}

	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, http.NoBody)
	if err != nil {
		return nil, "", fmt.Errorf("fetch thumbnail: %w", redact(err))
	}

	resp, err := s.http.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("fetch thumbnail: %w", redact(err))
	}

	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()

		if resp.StatusCode == http.StatusNotFound {
			return nil, "", sources.ErrNoArt
		}

		return nil, "", fmt.Errorf("fetch thumbnail: %w", &StatusError{Code: resp.StatusCode})
	}

	image, err := httpx.ReadImage(resp, sources.ArtLimit)
	if err != nil {
		return nil, "", fmt.Errorf("fetch thumbnail: %w", err)
	}

	return io.NopCloser(bytes.NewReader(image.Data)), image.Type, nil
}

// newThumbs returns an empty memory of thumbnails.
//
// Returns:
//   - *thumbs: the memory.
func newThumbs() *thumbs {
	return &thumbs{urls: make(map[string]string), order: nil, mu: sync.Mutex{}}
}

// get returns the thumbnail remembered for a ref.
//
// Parameters:
//   - ref: the video or playlist ID.
//
// Returns:
//   - string: the image URL, or "" when none is remembered.
func (t *thumbs) get(ref string) string {
	t.mu.Lock()
	defer t.mu.Unlock()

	return t.urls[ref]
}

// keep remembers the thumbnail to show for a ref, out of those yt-dlp listed for it.
//
// Parameters:
//   - ref: the video or playlist ID.
//   - list: its thumbnails, the best last.
func (t *thumbs) keep(ref string, list []thumbnail) {
	best := pickThumb(list)
	if ref == "" || best == "" {
		return
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	if _, known := t.urls[ref]; !known {
		t.order = append(t.order, ref)
	}

	t.urls[ref] = best

	if len(t.order) > thumbLimit {
		delete(t.urls, t.order[0])

		t.order = t.order[1:]
	}
}

// pickThumb picks the thumbnail to show: the largest square one, such as a song's cover, or
// else the largest, or else the last, which yt-dlp lists as its best.
//
// Parameters:
//   - list: the thumbnails.
//
// Returns:
//   - string: the image URL, or "" for no http or https thumbnail.
func pickThumb(list []thumbnail) string {
	var square, largest, last thumbnail

	for _, thumb := range list {
		if !IsLink(thumb.URL) {
			continue
		}

		last = thumb

		area := thumb.Width * thumb.Height

		if thumb.Width > 0 && thumb.Width == thumb.Height && area > square.Width*square.Height {
			square = thumb
		}

		if area > largest.Width*largest.Height {
			largest = thumb
		}
	}

	return firstOf(square.URL, largest.URL, last.URL)
}
