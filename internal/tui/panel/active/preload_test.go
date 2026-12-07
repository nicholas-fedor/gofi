// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package active

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	sourcemocks "github.com/nicholas-fedor/gofi/internal/source/mocks"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// TestPreloadServers covers the servers the TUI warms as it starts. Each server whose listings
// fill is asked once for the first page of its albums, as its listing will ask, and a failure is
// left for the listing to show. The active source, a source whose listings do not fill and a
// server that could not be built are left out, and with nothing to warm there is no command.
func TestPreloadServers(t *testing.T) {
	t.Parallel()

	run := ask.Under(t.Context())
	filling := catalog.Paging{Rows: 500, Fill: true, Local: false}

	// server returns a source that lists through browser, as a server does when fill says so.
	server := func(key string, browser source.Browser, fill bool) source.Connection {
		src := trackSource(key, key, browser)
		src.Sorts = catalog.AlbumSorts()

		if fill {
			src.Paging = filling
		}

		return src
	}

	first := catalog.AlbumQuery{Artist: "", Genre: "", Decade: 0, Offset: 0, Limit: 500, Sort: catalog.SortAdded}

	active := sourcemocks.NewMockBrowser(t)
	navidrome := sourcemocks.NewMockBrowser(t)
	navidrome.EXPECT().Albums(mock.Anything, first).Return(catalog.Page[catalog.Album]{}, nil).Once()

	plex := sourcemocks.NewMockBrowser(t)
	plex.EXPECT().Albums(mock.Anything, first).Return(catalog.Page[catalog.Album]{}, errUnreachable).Once()

	broken := server("jellyfin:3", sourcemocks.NewMockBrowser(t), true)
	broken.Err = errUnreachable

	sources := NewSources(t.Context(), sourcelist.NewFollower([]source.Connection{
		server("subsonic:9", active, true),
		server("subsonic:1", navidrome, true),
		server("plex:2", plex, true),
		server("youtube:4", sourcemocks.NewMockBrowser(t), false),
		broken,
	}))

	cmd := sources.PreloadServers(run)
	require.NotNil(t, cmd)
	assert.Nil(t, cmd(), "the preload delivers nothing")

	alone := NewSources(t.Context(), sourcelist.NewFollower([]source.Connection{server("subsonic:9", active, true)}))
	assert.Nil(t, alone.PreloadServers(run), "the active server alone is left to its view")
}
