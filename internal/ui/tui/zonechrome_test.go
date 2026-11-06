// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
)

// TestTabZoneLeavesCovers covers a click on a view of the sidebar from the views that cover the
// open view. The Search view stops, and the Now playing view closes. The Settings view closes,
// putting back the theme it previewed.
func TestTabZoneLeavesCovers(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)

	r.clickText(t, "Search artists", 0)
	require.True(t, r.m.view.search.Showing())
	r.clickText(t, "≡ Queue", 0)
	assert.False(t, r.m.view.search.Showing(), "the search stops")
	assert.Equal(t, tabQueue, r.m.view.tab)

	r.clickText(t, "Dissolved Girl", 36-nowPlayingRows)
	require.True(t, r.m.view.nowPlaying.Showing())
	r.clickText(t, "♫ Artists", 0)
	assert.False(t, r.m.view.nowPlaying.Showing(), "the Now playing view closes")
	assert.Equal(t, tabArtists, r.m.view.tab)

	r.clickText(t, "⚙ Settings", 0)
	require.NotNil(t, r.m.view.settings)

	kept := theme.Pick{Name: r.m.opts.Theme, Mode: r.m.opts.Appearance}
	col, row := r.cellOf(t, "gofi Light", 0)

	r.click(t, col, row)

	previewed := theme.Pick{Name: r.m.opts.Theme, Mode: r.m.opts.Appearance}
	require.NotEqual(t, kept, previewed, "the click previews")

	r.clickText(t, "◉ Albums", 0)
	assert.Nil(t, r.m.view.settings, "the Settings view closes")

	back := theme.Pick{Name: r.m.opts.Theme, Mode: r.m.opts.Appearance}
	assert.Equal(t, kept, back, "and puts back the kept theme")
	assert.Equal(t, tabAlbums, r.m.view.tab)
}

// TestTabZoneClosesDetail covers a click on the open view's own row, which goes back to the
// album list from the album detail, as the view's key does.
func TestTabZoneClosesDetail(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	col, row := r.cellOf(t, "Dummy", 0)

	r.doubleClick(t, col, row)
	require.True(t, detailShows(&r.m.view))

	r.clickText(t, "◉ Albums", 0)
	assert.False(t, detailShows(&r.m.view))
}

// TestSettingsZone covers the sidebar's Settings row. It opens the Settings view in place of the
// search or the Now playing view, closing them. A second click closes it.
func TestSettingsZone(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)

	r.clickText(t, "Search artists", 0)
	r.clickText(t, "⚙ Settings", 0)
	assert.False(t, r.m.view.search.Showing())
	require.NotNil(t, r.m.view.settings)

	r.clickText(t, "⚙ Settings", 0)
	assert.Nil(t, r.m.view.settings)

	r.clickText(t, "Dissolved Girl", 0)
	r.clickText(t, "⚙ Settings", 0)
	assert.False(t, r.m.view.nowPlaying.Showing())
	assert.NotNil(t, r.m.view.settings)
}

// TestSearchBoxZone covers the search box: a click opens the Search view in place of the Now
// playing view, and while the results have focus a click moves the focus back to the input. A
// click on the open box's scope searches the next scope.
func TestSearchBoxZone(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)

	r.clickText(t, "Dissolved Girl", 0)
	r.clickText(t, "Search artists", 0)
	assert.False(t, r.m.view.nowPlaying.Showing())
	require.True(t, r.m.view.search.Showing())

	r.m.view.search.Resume()
	r.m.keepZones()

	r.clickText(t, "/", 0)
	assert.True(t, r.m.view.search.Typing())

	r.clickText(t, "all sources", 0)
	assert.Contains(t, headerRow(r.m), r.m.lineup.All()[0].Name+" ▾", "the scope moves to the first source")
}

// TestSourceZones covers the sources of the sidebar. A click on a source makes it active and lists
// it. A click on the active one changes nothing. Add source asks to add one.
func TestSourceZones(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	_, before := r.m.lineup.Generation()

	r.clickText(t, "● Local", 0)
	_, after := r.m.lineup.Generation()
	assert.Equal(t, before, after, "the active source stays")

	r.clickText(t, "server 1", 0)
	assert.Equal(t, 1, activeIndex(r.m.lineup))
	assert.Equal(t, "server 1", r.m.view.albums.Source())
	assert.NotEmpty(t, r.server.queries, "the source is listed")

	col, row := r.cellOf(t, "Add source", 0)
	assert.Equal(t, addSourceZone{}, r.tagAt(col, row))
	r.click(t, col, row)
	assert.Equal(t, tabSources, r.m.view.tab, "the sidebar's Add source row opens the Sources view")
	assert.True(t, r.m.view.sources.MenuOpen(), "with its add source menu")
}

// TestHelpZoneCompact covers the help hint of the compact layout, which opens the overlay, and
// the overlay closing on a click over the player below it.
func TestHelpZoneCompact(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 80, 24)

	r.clickText(t, "help", 0)
	require.True(t, r.m.view.help.Open)

	r.click(t, 40, 21)
	assert.False(t, r.m.view.help.Open)
	assert.Equal(t, tea.MouseModeCellMotion, r.m.View().MouseMode)
}

// TestPlaylistsSidebarClicks covers a click on a source row. YouTube, which lists playlists alone,
// opens the Playlists view on it from the Albums tab. A server lists its playlists while the
// Playlists view shows. The local files, which keep none, open the Albums tab.
func TestPlaylistsSidebarClicks(t *testing.T) {
	t.Parallel()

	m, _ := playlistsModelWith(t, nil,
		playlistServer("subsonic:1", "Navidrome", newFakePlaylists()), youtubeLister(newFakePlaylists()),
	)

	drain(t, m, m.pickSource(2))
	assert.Equal(t, tabPlaylists, m.view.tab)
	assert.Equal(t, boardYouTubeKey, m.view.lists.SourceKey())

	drain(t, m, m.pickSource(1))
	assert.Equal(t, tabPlaylists, m.view.tab)
	assert.Equal(t, "subsonic:1", m.view.lists.SourceKey())

	drain(t, m, m.pickSource(0))
	assert.Equal(t, tabAlbums, m.view.tab)
	assert.Nil(t, m.pickSource(9), "no source sits there")
}
