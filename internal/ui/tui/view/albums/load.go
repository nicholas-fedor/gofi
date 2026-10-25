// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// Load asks the active source for the pages of albums missing around the cursor, under the
// current generation, so a source switch cancels them. While the artist filter is set, the pages
// hold only that artist's albums. While the grid shows, the pages cover its cards rather than the
// list's rows. The pages come in the order the sort menu puts in use.
//
// Returns:
//   - tea.Cmd: one command per missing page, or nil when there is no source or no page is
//     missing.
func (s *State) Load() tea.Cmd {
	if s.deps.Active() == nil {
		return nil
	}

	visible := s.rows
	if s.grid.on {
		visible = s.grid.Visible()
	}

	return s.fetch(s.albums.Missing(s.list.Cursor, visible))
}

// fetch asks the active source for pages of albums under the current generation, filtered to the
// artist while the artist filter is set, in the order in use for the listing, or for its favorite
// albums alone while Favorites only lists them.
//
// Parameters:
//   - pages: the indexes of the pages, which [paging.Window.Missing] has marked in flight.
//
// Returns:
//   - tea.Cmd: one command per page, or nil when there is no source or no page.
func (s *State) fetch(pages []int) tea.Cmd {
	src := s.deps.Active()
	if src == nil {
		return nil
	}

	ctx, gen := s.deps.Lineup.Generation()
	browser, size := src.Browser, s.albums.Size()

	if s.listsFavorites() {
		browser = s.deps.Favorites(browser, src.Key)
	}

	cmds := make([]tea.Cmd, 0, len(pages))
	for _, index := range pages {
		query := media.AlbumQuery{
			Artist: s.artist.Ref, Offset: index * size, Limit: size, Sort: s.order.inUse(s.artist),
		}

		cmds = append(cmds, askAlbums(ctx, gen, browser, src.Key, index, query))
	}

	return tea.Batch(cmds...)
}

// askAlbums returns the command that asks a source for one page of its albums.
//
// Parameters:
//   - ctx: the generation's context, which bounds the request.
//   - gen: the generation, which the answer carries.
//   - browser: the source's albums.
//   - key: the key of the source, which the answer carries.
//   - index: the index of the page, which the answer carries.
//   - query: the page to ask for.
//
// Returns:
//   - tea.Cmd: the command, which delivers a pageMsg.
func askAlbums(
	ctx context.Context, gen uint64, browser sources.Browser, key string, index int, query media.AlbumQuery,
) tea.Cmd {
	return func() tea.Msg {
		page, err := browser.Albums(ctx, query)
		if err != nil {
			err = fmt.Errorf("load albums: %w", err)
		}

		return pageMsg{err: err, key: key, page: page, index: index, gen: gen}
	}
}
