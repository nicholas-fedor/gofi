// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package active

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// PreloadServers asks each server the TUI lists for the first page of its albums, one server at a
// time, in the background. The server's listing cache then holds the page, along with what the
// server's driver keeps, so the server's albums show at once when the user first opens it.
//
// It leaves out the active source, since its view lists it already, and any source whose listings
// do not fill or that could not be built, such as the local files.
//
// Parameters:
//   - run: turns the preload into a command that runs outside the update loop.
//
// Returns:
//   - tea.Cmd: the preload, which delivers no message, or nil when no server is left to preload.
func (s *Sources) PreloadServers(run ask.Run) tea.Cmd {
	active, listed := s.activeKey(), s.follower.All()

	var servers []*source.Connection

	for i := range listed {
		src := &listed[i]
		if src.Key == active || !src.Paging.Fill || src.Browser == nil || src.Err != nil {
			continue
		}

		servers = append(servers, src)
	}

	if len(servers) == 0 {
		return nil
	}

	return run(func(ctx context.Context) tea.Msg {
		for _, src := range servers {
			_, err := src.Browser.Albums(ctx, src.FirstAlbums())
			// A failure is the listing's to show once the user opens the server, and the cache
			// keeps none.
			_ = err
		}

		return nil
	})
}
