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

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	welcomedialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/welcome"
	"github.com/nicholas-fedor/gofi/internal/tui/screen"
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
	// localName is what the sidebar calls the local files.
	localName = "Local"
	// youtubeHost is what the sidebar names a YouTube source's host.
	youtubeHost = "youtube.com"
	// soundcloudHost is what the sidebar names a SoundCloud source's host.
	soundcloudHost = "soundcloud.com"
)

// wiredModel is the root model of a test's TUI, with the parts that hold its owners, which the
// test reads and drives.
type wiredModel struct {
	*screen.Model
	*assembly.Parts
}

// modelConfig is what a test builds its TUI over: the options, the sources the TUI lists and the
// ui settings it starts with.
type modelConfig struct { // betteralign:ignore // The embedded options come first, as embeddedstructfieldcheck asks.
	assembly.Options

	// Listed are the sources the TUI lists, the local files first.
	Listed []source.Connection
	// Themes are the themes to choose from.
	Themes []*theme.Theme
	// Theme is the ui.theme setting.
	Theme string
	// Appearance is the ui.appearance setting: auto, dark or light.
	Appearance string
	// CoverArt is the ui.cover_art setting.
	CoverArt string
	// Mouse is the ui.mouse setting.
	Mouse bool
}

// newWired assembles a TUI over cfg as [New] does once it has read the settings, with no first run
// and q closing the TUI.
//
// Its work runs under the test's context.
//
// Parameters:
//   - tb: the test or benchmark.
//   - ctrl: the controller the TUI drives, or nil for none.
//   - cfg: the options, the sources and the ui settings.
//
// Returns:
//   - *wiredModel: the model with its parts.
func newWired(tb testing.TB, ctrl assembly.Controls, cfg *modelConfig) *wiredModel {
	tb.Helper()

	ui := settings.Interface{Theme: cfg.Theme, Appearance: cfg.Appearance, CoverArt: cfg.CoverArt, Mouse: cfg.Mouse}
	first := &assembly.Start{UI: &ui, Themes: cfg.Themes, Listed: cfg.Listed, Welcome: false, Quits: false}
	parts := assembly.Assemble(tb.Context(), ctrl, &cfg.Options, first)

	return &wiredModel{Model: parts.Screen, Parts: parts}
}

// adminLibrary is a source admin as the TUI's music library, which reads the music folders for the
// Sources view.
//
// No test asks it for the first run's setup.
type adminLibrary struct {
	*accounts.SourceAdmin
	welcomedialog.Setup
}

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
//   - []catalog.Album: the listing.
func boardListing(key string, length, at int, named []boardAlbum) []catalog.Album {
	albums := make([]catalog.Album, 0, length)

	for i := range length {
		album := boardAlbum{title: "Album", artist: "Artist", length: time.Hour, year: 2000}
		if i >= at && i-at < len(named) {
			album = named[i-at]
		}

		albums = append(albums, catalog.Album{
			Source: key, Ref: strconv.Itoa(i), Title: album.title, Artist: album.artist, Year: album.year,
			Tracks: 0, Duration: album.length,
		})
	}

	return albums
}

// modelOver builds a model over the browsers, without sending it a window size, so nothing is
// loaded. The first browser is the local files and the others are servers named "server 1" on,
// in order. It draws in gofi dark, and a mock controller with no expectations drives it.
//
// Parameters:
//   - tb: the test or benchmark.
//   - cfg: the options and the ui settings beyond the sources and the theme, such as ui.mouse.
//   - browsers: the browsers of the sources, in display order.
//
// Returns:
//   - *wiredModel: the model.
//   - *mocks.MockControls: the controller mock, for setting expectations.
func modelOver(tb testing.TB, cfg *modelConfig, browsers ...source.Browser) (*wiredModel, *mocks.MockControls) {
	tb.Helper()

	themes, err := theme.Builtin()
	require.NoError(tb, err)

	srcs := make([]source.Connection, 0, len(browsers))
	for i, browser := range browsers {
		key, name := source.LocalKey, localName
		if i > 0 {
			key, name = "server:"+strconv.Itoa(i), "server "+strconv.Itoa(i)
		}

		srcs = append(srcs, withCapabilities(source.Connection{
			Browser: browser, Searcher: nil, Err: nil, Key: key, Name: name, Kind: key,
			Status: source.StatusUnchecked, InSearch: true,
		}))
	}

	cfg.Listed, cfg.Themes, cfg.Theme, cfg.Appearance, cfg.Log = srcs, themes, "gofi", "dark", zerolog.Nop()

	ctrl := mocks.NewMockControls(tb)

	return newWired(tb, ctrl, cfg), ctrl
}

// tabsModel builds a model over the browsers at a window size with the mouse on, as ui.mouse
// defaults to, with every page the first frame asks for landed. The first browser is the local
// files and the others are servers named "server 1" on, in order. A mock controller with no
// expectations drives it.
//
// Parameters:
//   - tb: the test or benchmark.
//   - width: the window width.
//   - height: the window height.
//   - browsers: the browsers of the sources, in display order.
//
// Returns:
//   - *wiredModel: the model.
//   - *mocks.MockControls: the controller mock, for setting expectations.
func tabsModel(tb testing.TB, width, height int, browsers ...source.Browser) (*wiredModel, *mocks.MockControls) {
	tb.Helper()

	m, ctrl := modelOver(tb, &modelConfig{Mouse: true}, browsers...)

	_, cmd := m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	drain(tb, m, cmd)

	return m, ctrl
}

// testCall returns a caller that runs each controller call at once under the test's context,
// and delivers its failure as an [ask.CallFailedMsg], as the model's own controller calls deliver
// theirs.
func testCall(t *testing.T) ask.Call {
	t.Helper()

	return func(fn func(ctx context.Context) error) tea.Cmd {
		return func() tea.Msg {
			err := fn(t.Context())
			if err != nil {
				return ask.CallFailedMsg{Err: err}
			}

			return nil
		}
	}
}

// withCapabilities returns conn with the capabilities its parts implement, so a fake declares
// them by its methods: the artist and track listings and the refresh of its browser, and the
// warmer and the availability of its playlists or its searcher.
//
// Parameters:
//   - conn: the connection, with its parts set.
//
// Returns:
//   - source.Connection: conn with its capabilities.
func withCapabilities(conn source.Connection) source.Connection {
	conn.Artists, _ = conn.Browser.(source.ArtistBrowser)
	conn.Tracks, _ = conn.Browser.(source.TrackBrowser)

	if cached, ok := conn.Browser.(interface{ Refresh() }); ok {
		conn.Refresh = cached.Refresh
	}

	for _, part := range []any{conn.Searcher, conn.Lists} {
		if warm, ok := part.(source.Warmer); ok && conn.Warm == nil {
			conn.Warm = warm
		}

		if avail, ok := part.(source.AvailabilityChecker); ok && conn.Avail == nil {
			conn.Avail = avail
		}
	}

	return conn
}
