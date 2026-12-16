// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ranged"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// thumbs remembers the thumbnail to show for each video and playlist the source listed. It
// remembers only the latest 2,048 refs, in memory alone. The art of a listed video or playlist is
// fetched from the image yt-dlp or the Data API named for it.
type thumbs struct {
	// urls maps a ref to its thumbnail.
	urls map[string]string
	// order lists the remembered refs, the oldest first.
	order []string
	// mu guards the thumbnails and their order.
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

// imageHosts are the hosts, with their subdomains, that gofi fetches YouTube's thumbnails from:
// i.ytimg.com for videos and playlists, and lh3.googleusercontent.com for a song's square cover.
var imageHosts = []string{"ytimg.com", "googleusercontent.com"}

// Art fetches the thumbnail of a video or a playlist that the listing named. That is a square
// one when there is one, such as a YouTube Music song's cover, and the largest otherwise. A
// video the source has not listed since gofi started shows its standard thumbnail. A playlist it
// has not listed, such as the one a restored queue's videos came from, is looked up. A Google
// account looks it up through the Data API. Otherwise, or when the API has no image for it,
// yt-dlp looks it up and lists its first video alone. The image a lookup finds is remembered,
// and so is a playlist with no image. gofi looks up neither of them again.
//
// Parameters:
//   - ctx: bounds the lookup and the request.
//   - album: the video or playlist ID, as a track's AlbumRef or a playlist's Ref names it.
//
// Returns:
//   - [io.ReadCloser]: the image.
//   - string: its media type, such as image/jpeg.
//   - error: [source.ErrNoArt] when neither the playlist nor its first video has a thumbnail,
//     or the lookup or request failure.
func (s *service) Art(ctx context.Context, album string) (io.ReadCloser, string, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	target, err := s.artTarget(ctx, album)
	if err != nil {
		return nil, "", err
	}

	if target == "" {
		return nil, "", source.ErrNoArt
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, http.NoBody)
	if err != nil {
		return nil, "", fmt.Errorf("fetch thumbnail: %w", httpx.RedactHost(err))
	}

	resp, err := s.art.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("fetch thumbnail: %w", httpx.RedactHost(err))
	}

	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()

		if resp.StatusCode == http.StatusNotFound {
			return nil, "", source.ErrNoArt
		}

		return nil, "", fmt.Errorf("fetch thumbnail: %w", &ranged.StatusError{Code: resp.StatusCode})
	}

	image, err := httpx.ReadImage(resp, source.ArtLimit)
	if err != nil {
		return nil, "", fmt.Errorf("fetch thumbnail: %w", err)
	}

	return io.NopCloser(bytes.NewReader(image.Data)), image.Type, nil
}

// artTarget returns the image to show for a video or a playlist.
//
// Parameters:
//   - ctx: bounds a lookup.
//   - album: the video or playlist ID.
//
// Returns:
//   - string: the image URL, or "" when there is none.
//   - error: the failure of the lookup.
func (s *service) artTarget(ctx context.Context, album string) (string, error) {
	target, known := s.thumbs.lookup(album)

	switch {
	case known:
		return target, nil
	case links.VideoID.MatchString(album):
		return fmt.Sprintf(videoThumb, album), nil
	case links.PlaylistID.MatchString(album):
		return s.playlistThumb(ctx, album)
	default:
		// A ref that names neither a video nor a playlist has no art.
		return "", nil
	}
}

// listedThumbs lists a playlist with its first video alone, and returns the thumbnails to pick
// from: the playlist's own, or else its first video's, or else that video's standard one.
//
// Parameters:
//   - ctx: bounds the run.
//   - playlist: the playlist ID.
//
// Returns:
//   - []thumbnail: the thumbnails, or none when the playlist has none or is gone.
//   - error: an error for a video's ID, or the run's failure.
func (s *service) listedThumbs(ctx context.Context, playlist string) ([]thumbnail, error) {
	page, err := links.PlaylistPage(playlist)
	if err != nil {
		return nil, err
	}

	args, err := s.args()
	if err != nil {
		return nil, err
	}

	listing, err := s.list(ctx, args.FirstEntry(page))

	switch {
	case errors.Is(err, ytdlp.ErrUnavailable):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("look up the thumbnail of %s: %w", playlist, err)
	default:
		// The listing has the playlist's thumbnails, and its first video's.
	}

	if pickThumb(listing.Thumbnails) != "" || len(listing.Entries) == 0 {
		return listing.Thumbnails, nil
	}

	first := &listing.Entries[0]
	if pickThumb(first.Thumbnails) != "" || !links.VideoID.MatchString(first.ID) {
		return first.Thumbnails, nil
	}

	return []thumbnail{{URL: fmt.Sprintf(videoThumb, first.ID), Width: 0, Height: 0}}, nil
}

// playlistThumb looks up the thumbnail of a playlist whose thumbnail the source does not know,
// and remembers what it finds. For a Google account, that is the image the Data API names.
// Otherwise, or when the API cannot say, it is the image yt-dlp gives when it lists the playlist
// with its first video. A playlist the listing named through browser cookies, such as Watch
// later, looks up its image through them too. A playlist with none is remembered as having none.
//
// Parameters:
//   - ctx: bounds the lookup.
//   - playlist: the playlist ID.
//
// Returns:
//   - string: the image URL, or "" when neither the playlist nor its first video has one, or
//     the playlist is gone.
//   - error: an error for a video's ID, or the yt-dlp run's failure.
func (s *service) playlistThumb(ctx context.Context, playlist string) (string, error) {
	if s.session != nil && !s.library.byCookies(playlist) {
		found, err := s.session.PlaylistsByID(ctx, playlist)
		if err == nil && len(found) > 0 {
			s.thumbs.keep(playlist, thumbnailsOf(found[0].Thumbnails))
		}

		target, known := s.thumbs.lookup(playlist)
		if known {
			return target, nil
		}
	}

	list, err := s.listedThumbs(ctx, playlist)
	if err != nil {
		return "", err
	}

	s.thumbs.keep(playlist, list)

	target, known := s.thumbs.lookup(playlist)
	if !known {
		s.thumbs.miss(playlist)
	}

	return target, nil
}

// newThumbs returns an empty memory of thumbnails.
//
// Returns:
//   - *thumbs: the memory.
func newThumbs() *thumbs {
	return &thumbs{urls: make(map[string]string), order: nil, mu: sync.Mutex{}}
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

	t.remember(ref, best)
}

// lookup returns what is remembered of a ref's thumbnail.
//
// Parameters:
//   - ref: the video or playlist ID.
//
// Returns:
//   - string: the image URL, or "" for a ref remembered as having none.
//   - bool: whether anything is remembered of the ref.
func (t *thumbs) lookup(ref string) (string, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()

	target, known := t.urls[ref]

	return target, known
}

// miss remembers that a ref has no thumbnail, so it is not looked up again.
//
// Parameters:
//   - ref: the playlist ID.
func (t *thumbs) miss(ref string) {
	if ref == "" {
		return
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	t.remember(ref, "")
}

// remember stores what a ref's thumbnail is, dropping the oldest ref past 2,048 refs. The
// caller holds mu.
//
// Parameters:
//   - ref: the video or playlist ID.
//   - target: the image URL, or "" for none.
func (t *thumbs) remember(ref, target string) {
	if _, known := t.urls[ref]; !known {
		t.order = append(t.order, ref)
	}

	t.urls[ref] = target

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
		if !links.IsLink(thumb.URL) {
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

// onImageHost reports whether gofi fetches a thumbnail from an address: an https address on one
// of YouTube's image hosts, ytimg.com and googleusercontent.com, or a subdomain of one.
//
// Parameters:
//   - target: the thumbnail's address.
//
// Returns:
//   - bool: whether gofi fetches it.
func onImageHost(target *url.URL) bool {
	return target.Scheme == "https" && httpx.InDomains(target.Hostname(), imageHosts)
}
