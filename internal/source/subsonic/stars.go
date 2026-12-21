// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic/api"
)

// The server keeps its user's favorites, which it calls stars.
var _ source.Starrer = (*server)(nil)

// Star marks songs, albums, and artists as the user's favorites through one star call.
//
// Parameters:
//   - ctx: bounds the calls, within the API timeout.
//   - refs: the IDs of the songs, albums, and artists.
//
// Returns:
//   - error: the call failure.
func (s *server) Star(ctx context.Context, refs source.StarRefs) error {
	return s.mark(ctx, refs, s.client.Star, "star")
}

// Starred lists the songs, albums, and artists the server keeps as its user's favorites through one
// getStarred2 call. A song without an ID is left out because it cannot play.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//
// Returns:
//   - source.Starred: the favorites, each with when the user marked it.
//   - error: the call failure.
func (s *server) Starred(ctx context.Context) (source.Starred, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	list, err := s.client.Starred(ctx)
	if err != nil {
		return source.Starred{}, fmt.Errorf("list starred: %w", err)
	}

	starred := source.Starred{
		Tracks:  make([]source.Marked[catalog.Track], 0, len(list.Song)),
		Albums:  make([]source.Marked[catalog.Album], 0, len(list.Album)),
		Artists: make([]source.Marked[catalog.Artist], 0, len(list.Artist)),
	}

	for i := range list.Song {
		track, ok := s.track(&list.Song[i])
		if ok {
			starred.Tracks = append(starred.Tracks,
				source.Marked[catalog.Track]{At: list.Song[i].StarredAt(), Item: track})
		}
	}

	for _, album := range list.Album {
		starred.Albums = append(starred.Albums,
			source.Marked[catalog.Album]{At: album.StarredAt(), Item: s.album(&album)})
	}

	for i := range list.Artist {
		starred.Artists = append(starred.Artists,
			source.Marked[catalog.Artist]{At: list.Artist[i].StarredAt(), Item: s.artist(&list.Artist[i])})
	}

	return starred, nil
}

// Stars returns the server itself, which keeps its user's favorites.
//
// Returns:
//   - source.Starrer: the server.
func (s *server) Stars() source.Starrer { //nolint:ireturn // The source.Server interface returns it.
	return s
}

// Unstar unmarks songs, albums, and artists as the user's favorites through one unstar call.
//
// Parameters:
//   - ctx: bounds the calls, within the API timeout.
//   - refs: the IDs of the songs, albums, and artists.
//
// Returns:
//   - error: the call failure.
func (s *server) Unstar(ctx context.Context, refs source.StarRefs) error {
	return s.mark(ctx, refs, s.client.Unstar, "unstar")
}

// mark sends one star or unstar call, as a form where the server takes one, since a selection can
// name hundreds of songs.
//
// Parameters:
//   - ctx: bounds the calls, within the API timeout.
//   - refs: the IDs of the songs, albums, and artists.
//   - call: the client's call.
//   - name: the call's name, for the error.
//
// Returns:
//   - error: the failure to check the server's extensions, or the call failure.
func (s *server) mark(
	ctx context.Context, refs source.StarRefs,
	call func(ctx context.Context, via api.Encoding, refs *source.StarRefs) error, name string,
) error {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	via, err := s.encoding(ctx)
	if err != nil {
		return err
	}

	err = call(ctx, via, &refs)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	return nil
}
