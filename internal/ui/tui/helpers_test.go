// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"strconv"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
	sourcemocks "github.com/nicholas-fedor/gofi/internal/sources/mocks"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
	searchmocks "github.com/nicholas-fedor/gofi/internal/sources/search/mocks"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// Listings the design boards show.
const (
	// boardServerName is the display name of the Navidrome server the boards list.
	boardServerName = "Navidrome"
	// boardServerHost is the host of the Navidrome server's address, as the Sources board shows
	// it in https://music.home.lan.
	boardServerHost = "music.home.lan"
	// menuLocalCount is the count the source menu boards show for the local files.
	menuLocalCount = 1046
	// menuServerCount is the count the source menu boards show for the Navidrome server.
	menuServerCount = 2104
)

// boardAlbum is an album as a design board lists it.
type boardAlbum struct {
	// title is the album name.
	title string
	// artist is the album artist.
	artist string
	// length is the album length.
	length time.Duration
	// year is the release year.
	year int
}

// boardListing returns a source's listing of albums, with the named albums from row at on and
// filler albums in every other row. Each album's ref is its row.
//
// Parameters:
//   - key: the key of the source, which every album carries.
//   - length: how many albums the listing holds.
//   - at: the row of the first named album.
//   - named: the albums the board names, in order.
//
// Returns:
//   - []sources.Album: the listing.
func boardListing(key string, length, at int, named []boardAlbum) []sources.Album {
	albums := make([]sources.Album, 0, length)

	for i := range length {
		album := boardAlbum{title: "Album", artist: "Artist", length: time.Hour, year: 2000}
		if i >= at && i-at < len(named) {
			album = named[i-at]
		}

		albums = append(albums, sources.Album{
			Source: key, Ref: strconv.Itoa(i), Title: album.title, Artist: album.artist, Year: album.year,
			Tracks: 0, Duration: album.length,
		})
	}

	return albums
}

// listingPage returns one page of a listing as a source with pages of [paging.DefaultPageSize] albums
// returns it.
//
// Parameters:
//   - albums: the listing.
//   - index: the index of the page.
//   - total: the total the source reports, or [sources.TotalUnknown].
//
// Returns:
//   - sources.Page[sources.Album]: the page.
func listingPage(albums []sources.Album, index, total int) sources.Page[sources.Album] {
	first := min(index*paging.DefaultPageSize, len(albums))
	last := min(first+paging.DefaultPageSize, len(albums))

	return sources.Page[sources.Album]{Items: albums[first:last], Total: total}
}

// lineup returns n sources keyed s0, s1 and on, each browsing and searching through a mock with
// no expectations, so switching or refreshing that calls a source fails the test.
func lineup(t *testing.T, n int) []Source {
	t.Helper()

	list := make([]Source, 0, n)
	for i := range n {
		list = append(list, Source{
			Browser: sourcemocks.NewMockBrowser(t), Searcher: searchmocks.NewMockSearcher(t), Err: nil,
			Key: "s" + strconv.Itoa(i), Name: "source " + strconv.Itoa(i), Kind: "subsonic",
			Status: StatusUnchecked, InSearch: true,
		})
	}

	return list
}

// modelOver builds a model over the browsers, without sending it a window size, so nothing is
// loaded. The first browser is the local files and the others are servers named "server 1" on,
// in order. A mock controller with no expectations drives it.
//
// Parameters:
//   - t: the test.
//   - browsers: the browsers of the sources, in display order.
//
// Returns:
//   - *Model: the model.
//   - *mocks.MockControls: the controller mock, for setting expectations.
func modelOver(t *testing.T, browsers ...sources.Browser) (*Model, *mocks.MockControls) {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	srcs := make([]Source, 0, len(browsers))
	for i, browser := range browsers {
		key, name := sources.LocalKey, localName
		if i > 0 {
			key, name = "server:"+strconv.Itoa(i), "server "+strconv.Itoa(i)
		}

		srcs = append(srcs, Source{
			Browser: browser, Searcher: nil, Err: nil, Key: key, Name: name, Kind: key,
			Status: StatusUnchecked, InSearch: true,
		})
	}

	ctrl := mocks.NewMockControls(t)
	m := NewModel(t.Context(), ctrl, &Options{
		Sources: srcs, Themes: themes, Theme: "gofi", Appearance: "dark", Log: zerolog.Nop(),
	})

	return m, ctrl
}

// tabsModel builds the model of modelOver at a window size, with every page the first frame
// asks for landed.
//
// Parameters:
//   - t: the test.
//   - width: the window width.
//   - height: the window height.
//   - browsers: the browsers of the sources, in display order.
//
// Returns:
//   - *Model: the model.
//   - *mocks.MockControls: the controller mock, for setting expectations.
func tabsModel(t *testing.T, width, height int, browsers ...sources.Browser) (*Model, *mocks.MockControls) {
	t.Helper()

	m, ctrl := modelOver(t, browsers...)

	_, cmd := m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	drain(t, m, cmd)

	return m, ctrl
}

// testConnector returns a connector with the opener of every server kind, as gofi runs with.
//
// Returns:
//   - accounts.Connector: the connector.
func testConnector() accounts.Connector {
	return accounts.NewConnector(map[string]accounts.Opener{
		accounts.KindSubsonic: subsonic.Open, accounts.KindJellyfin: jellyfin.Open, accounts.KindPlex: plex.Open,
	})
}

// testCall returns a caller that runs each controller call at once under the test's context,
// and delivers its failure as an errMsg, as [Model.call] does.
func testCall(t *testing.T) callFunc {
	t.Helper()

	return func(fn func(ctx context.Context) error) tea.Cmd {
		return func() tea.Msg {
			err := fn(t.Context())
			if err != nil {
				return errMsg{err: err}
			}

			return nil
		}
	}
}
