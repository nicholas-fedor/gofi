// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
)

// Every kind of server fetches cover art, and so does the sign-in wrapper around each.
var (
	_ sources.ArtFetcher = signInServer{server: nil}
	_ sources.ArtFetcher = (*subsonicServer)(nil)
	_ sources.ArtFetcher = (*jellyfinServer)(nil)
	_ sources.ArtFetcher = (*plexServer)(nil)
)

// Art returns an album's cover image.
//
// Parameters:
//   - ctx: bounds the requests.
//   - album: the album's Ref.
//
// Returns:
//   - [io.ReadCloser]: the image, read whole.
//   - string: the media type the server sent.
//   - error: [sources.ErrNoArt] for an album without a cover, or the server's failure,
//     matching [sources.ErrSignIn] when signing in again fixes it.
func (s signInServer) Art(ctx context.Context, album string) (io.ReadCloser, string, error) {
	body, mediaType, err := s.server.Art(ctx, album)
	if err != nil {
		return nil, "", signIn(err)
	}

	return body, mediaType, nil
}

// Art returns an album's or a playlist's cover image through getCoverArt, scaled to
// [sources.ArtSize] pixels a side: an album's by its ID, and a playlist's by the cover art ID
// the playlist listing gave it, or by its ID before a listing. The signature goes in the
// request's query only, and failures carry the redacted URL.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - album: the album ID or the playlist ID.
//
// Returns:
//   - [io.ReadCloser]: the image, read whole.
//   - string: the media type the server sent.
//   - error: [sources.ErrNoArt] for an album or a playlist without a cover, or the call failure.
func (s *subsonicServer) Art(ctx context.Context, album string) (io.ReadCloser, string, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	return picture(s.client.CoverArt(ctx, s.coverID(album), sources.ArtSize))
}

// Art returns an album's or a playlist's primary image, scaled to at most [sources.ArtSize]
// pixels a side. The token goes in the Authorization header only.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - album: the album's or the playlist's item ID.
//
// Returns:
//   - [io.ReadCloser]: the image, read whole.
//   - string: the media type the server sent.
//   - error: [sources.ErrNoArt] for an item without a primary image, or the call failure.
func (s *jellyfinServer) Art(ctx context.Context, album string) (io.ReadCloser, string, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	return picture(s.client.PrimaryImage(ctx, album, sources.ArtSize))
}

// Art returns an album's thumbnail, or a playlist's poster or composite, as the server stores
// it, renewing the token once if the server refuses it. A playlist's image is the one the last
// playlist listing named, and a playlist not listed yet is asked for its own thumbnail. The
// token goes in the X-Plex-Token header only.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - album: the album's or the playlist's rating key.
//
// Returns:
//   - [io.ReadCloser]: the image, read whole.
//   - string: the media type the server sent.
//   - error: [sources.ErrNoArt] for an item without an image, or the call failure.
func (s *plexServer) Art(ctx context.Context, album string) (io.ReadCloser, string, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	path, isPlaylist := s.playlistImage(album)

	return picture(plex.WithRefresh(ctx, s, func(server *plex.Server) (httpx.Image, error) {
		if isPlaylist {
			return server.Image(ctx, path)
		}

		return server.Thumb(ctx, album)
	}))
}

// picture turns a downloaded cover into what [sources.ArtFetcher.Art] returns. A server that
// has no image for the album, or sends an empty one, has no cover art for it.
//
// Parameters:
//   - img: the downloaded image.
//   - err: the download's failure, or nil.
//
// Returns:
//   - [io.ReadCloser]: the image, or nil on failure.
//   - string: the media type the server sent.
//   - error: err, also matching [sources.ErrNoArt] when the album has no cover.
func picture(img httpx.Image, err error) (io.ReadCloser, string, error) {
	switch {
	case err == nil:
		return io.NopCloser(bytes.NewReader(img.Data)), img.Type, nil
	case missingArt(err):
		return nil, "", fmt.Errorf("%w: %w", sources.ErrNoArt, err)
	default:
		return nil, "", err
	}
}

// missingArt reports whether a download failed because the server has no image: it does not
// have the item or its image, or it sent an empty one.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - bool: whether the album has no cover art on the server.
func missingArt(err error) bool {
	return slices.ContainsFunc([]error{
		subsonic.ErrNotFound,
		jellyfin.ErrNotFound,
		plex.ErrNotFound,
		httpx.ErrEmptyImage,
	}, func(target error) bool { return errors.Is(err, target) })
}
