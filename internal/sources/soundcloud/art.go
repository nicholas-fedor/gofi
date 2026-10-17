// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
)

// Art returns the artwork of a track or a playlist at 500 pixels a side: its own artwork, or a
// track's uploader's avatar when it has none. A track or playlist no listing named is looked up
// first. The artwork comes from SoundCloud's CDN without the account's token.
//
// Parameters:
//   - ctx: bounds the calls.
//   - ref: the track's or playlist's URN.
//
// Returns:
//   - [io.ReadCloser]: the image.
//   - string: the media type the CDN gave, or "".
//   - error: [sources.ErrNoArt] for Likes, Reposts, and a track or playlist without artwork,
//     [ErrBadRef], or the failure to fetch it.
func (s *Source) Art(ctx context.Context, ref string) (io.ReadCloser, string, error) {
	found, ok := s.known.get(ref)
	if !ok {
		var err error

		found, err = s.lookUp(ctx, ref)
		if err != nil {
			return nil, "", err
		}
	}

	if found.artwork == "" {
		return nil, "", sources.ErrNoArt
	}

	target, err := url.Parse(artURL(found.artwork))
	if err != nil || (target.Scheme != schemeHTTPS && target.Scheme != s.api.base.Scheme) || s.api.onAPI(target) {
		return nil, "", fmt.Errorf("%w: the artwork's address is not one gofi fetches", sources.ErrNoArt)
	}

	return s.fetchArt(ctx, target)
}

// fetchArt fetches an artwork from the CDN, without the account's token.
//
// Parameters:
//   - ctx: bounds the request and the read.
//   - target: the artwork's address.
//
// Returns:
//   - [io.ReadCloser]: the image.
//   - string: the media type the CDN gave, or "".
//   - error: [sources.ErrNoArt] for an artwork the CDN does not have, errArtRefused, or the
//     failure to fetch it.
func (s *Source) fetchArt(ctx context.Context, target *url.URL) (io.ReadCloser, string, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), http.NoBody)
	if err != nil {
		return nil, "", fmt.Errorf("fetch artwork: %w", httpx.Redact(err))
	}

	resp, err := s.media.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("fetch artwork: %w", httpx.Redact(err))
	}

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		_ = resp.Body.Close()

		return nil, "", sources.ErrNoArt
	default:
		_ = resp.Body.Close()

		return nil, "", fmt.Errorf("fetch artwork: %w: HTTP %d", errArtRefused, resp.StatusCode)
	}

	image, err := httpx.ReadImage(resp, sources.ArtLimit)
	if err != nil {
		return nil, "", fmt.Errorf("fetch artwork: %w", err)
	}

	return io.NopCloser(bytes.NewReader(image.Data)), image.Type, nil
}

// lookUp reads a track or a playlist no listing named, for its artwork.
//
// Parameters:
//   - ctx: bounds the call.
//   - ref: the track's or playlist's URN.
//
// Returns:
//   - note: what SoundCloud says of it.
//   - error: [sources.ErrNoArt] for Likes and Reposts, [ErrBadRef], or the call's failure.
func (s *Source) lookUp(ctx context.Context, ref string) (note, error) {
	switch {
	case ref == LikesRef, ref == RepostsRef:
		return note{}, sources.ErrNoArt
	case trackURN.MatchString(ref):
		var item track

		err := s.api.get(ctx, s.api.path(nil, "tracks", ref), &item)
		if err != nil {
			return note{}, fmt.Errorf("read %s: %w", ref, err)
		}

		item.URN = ref
		s.trackOf(&item)
	case playlistURN.MatchString(ref):
		var item playlist

		err := s.api.get(ctx, s.api.path(url.Values{"show_tracks": {"false"}}, "playlists", ref), &item)
		if err != nil {
			return note{}, fmt.Errorf("read %s: %w", ref, err)
		}

		item.URN = ref
		s.playlistOf(&item)
	default:
		return note{}, fmt.Errorf("%w: %q", ErrBadRef, ref)
	}

	found, _ := s.known.get(ref)

	return found, nil
}
