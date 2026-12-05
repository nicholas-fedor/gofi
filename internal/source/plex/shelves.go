// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/plex/pms"
)

// sectionChoices asks a server for the choices one filter of a music library's albums offers,
// such as its genres. The method expressions (*pms.MediaServer).AlbumGenres and
// (*pms.MediaServer).AlbumDecades do so.
type sectionChoices[T any] func(server *pms.MediaServer, ctx context.Context, sectionKey string) ([]T, error)

// Shelves returns the server's genre and decade listings: the genres the albums of its music
// libraries carry, and the decades they come from.
//
// Returns:
//   - source.Shelves: the listings.
func (s *server) Shelves() source.Shelves {
	return source.Shelves{Genres: s.genres, Decades: s.decades}
}

// decades lists the decades the albums of every music library come from, newest first, each by
// its first year.
//
// Parameters:
//   - ctx: bounds the calls, each within the API timeout.
//
// Returns:
//   - []int: the decades.
//   - error: the call failure.
func (s *server) decades(ctx context.Context) ([]int, error) {
	decades, err := fromSections(ctx, s, "decades", (*pms.MediaServer).AlbumDecades)
	if err != nil {
		return nil, err
	}

	slices.Sort(decades)
	slices.Reverse(decades)

	return slices.Compact(decades), nil
}

// genres lists the genres the albums of every music library carry, in name order. Each library
// keys a genre with a tag ID of its own, so a genre two libraries share is listed once by its
// name.
//
// Parameters:
//   - ctx: bounds the calls, each within the API timeout.
//
// Returns:
//   - []string: the genres.
//   - error: the call failure.
func (s *server) genres(ctx context.Context) ([]string, error) {
	genres, err := fromSections(ctx, s, "genres", (*pms.MediaServer).AlbumGenres)
	if err != nil {
		return nil, err
	}

	// Names sort ignoring case, and then exactly, so that equal names sit together and compact to one.
	slices.SortFunc(genres, func(a, b string) int {
		return cmp.Or(strings.Compare(strings.ToLower(a), strings.ToLower(b)), strings.Compare(a, b))
	})

	return slices.Compact(genres), nil
}

// fromSections gathers the choices one filter of each music library's albums offers, renewing the
// token once when the server refuses it.
//
// Parameters:
//   - ctx: bounds the calls, each within the API timeout.
//   - srv: the server.
//   - kind: names the choices in errors, such as genres.
//   - ask: asks one library for its choices.
//
// Returns:
//   - []T: every library's choices, in the server's order of the libraries.
//   - error: the call failure.
func fromSections[T any](ctx context.Context, srv *server, kind string, ask sectionChoices[T]) ([]T, error) {
	sections, err := srv.musicSections(ctx)
	if err != nil {
		return nil, err
	}

	var gathered []T

	for _, section := range sections {
		choices, askErr := withRefresh(ctx, srv, func(server *pms.MediaServer) ([]T, error) {
			callCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
			defer cancel()

			return ask(server, callCtx, section.Key)
		})
		if askErr != nil {
			return nil, fmt.Errorf("list %s: %w", kind, askErr)
		}

		gathered = append(gathered, choices...)
	}

	return gathered, nil
}
