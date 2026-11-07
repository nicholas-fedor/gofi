// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/list"
)

// Load asks the active source for the pages of albums missing around the cursor. It asks under
// the current generation, so a source switch cancels them. While the artist filter is set, the
// pages hold only that artist's albums. While the grid shows, the pages cover its cards rather
// than the list's rows. The pages come in the order the sort menu puts in use. An open album
// detail asks for its tracks again in a new generation, such as after a refresh.
//
// Returns:
//   - tea.Cmd: one command per missing page and the album detail's tracks, or nil when there is
//     no source or nothing is missing.
func (s *State) Load() tea.Cmd {
	src, ok := s.rt.Lineup.Active()
	if !ok {
		return nil
	}

	ctx, gen := s.rt.Lineup.Generation()

	s.albums.Follow(src.Key, gen, s.pager(&src))

	if s.grid.On() {
		return tea.Batch(s.albums.LoadAround(ctx, gen, s.grid.Visible()), s.detail.Load())
	}

	return tea.Batch(s.albums.Load(ctx, gen), s.detail.Load())
}

// pager returns what asks a source for a page of albums, in the order in use for the listing.
// While the artist filter is set, the pages are filtered to the artist. While Favorites only
// lists them, the pages hold the source's favorite albums alone.
//
// Parameters:
//   - src: the active source.
//
// Returns:
//   - list.Pager[media.Album]: the pager, which reads nothing of the state when it asks.
func (s *State) pager(src *source.Connection) list.Pager[media.Album] {
	browser, artist, order := src.Browser, s.artist.Ref, s.order.inUse(s.artist)

	if s.listsFavorites() {
		browser = favoriteAlbums{lister: s.rt.Favorites, browser: browser, key: src.Key}
	}

	return func(ctx context.Context, offset, limit int) (media.Page[media.Album], error) {
		page, err := browser.Albums(ctx, media.AlbumQuery{Artist: artist, Offset: offset, Limit: limit, Sort: order})
		if err != nil {
			return media.Page[media.Album]{}, fmt.Errorf("load albums: %w", err)
		}

		return page, nil
	}
}
