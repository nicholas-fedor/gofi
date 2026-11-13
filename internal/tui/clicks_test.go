// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"strconv"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/chrome"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/player"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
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
	assert.Equal(t, panelview.TabQueue, r.m.view.tab)

	r.clickText(t, "Dissolved Girl", 36-nowPlayingRows)
	require.True(t, r.m.view.nowPlaying.Showing())
	r.clickText(t, "♫ Artists", 0)
	assert.False(t, r.m.view.nowPlaying.Showing(), "the Now playing view closes")
	assert.Equal(t, panelview.TabArtists, r.m.view.tab)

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
	assert.Equal(t, panelview.TabAlbums, r.m.view.tab)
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
	assert.Contains(t, headerRow(r.m), r.m.follower.All()[0].Name+" ▾", "the scope moves to the first source")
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
	assert.Equal(t, 1, activeIndex(r.m))
	assert.Equal(t, "server 1", r.m.view.albums.Source())
	assert.NotEmpty(t, r.server.queries, "the source is listed")

	col, row := r.cellOf(t, "Add source", 0)
	assert.Equal(t, chrome.AddSourceZone{}, r.tagAt(col, row))
	r.click(t, col, row)
	assert.Equal(t, panelview.TabSources, r.m.view.tab, "the sidebar's Add source row opens the Sources view")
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
	assert.Equal(t, panelview.TabPlaylists, m.view.tab)
	assert.Equal(t, boardYouTubeKey, m.view.lists.SourceKey())

	drain(t, m, m.pickSource(1))
	assert.Equal(t, panelview.TabPlaylists, m.view.tab)
	assert.Equal(t, "subsonic:1", m.view.lists.SourceKey())

	drain(t, m, m.pickSource(0))
	assert.Equal(t, panelview.TabAlbums, m.view.tab)
	assert.Nil(t, m.pickSource(9), "no source sits there")
}

// TestNowViewZone covers the art and the info block. A click opens the Now playing view in place of
// the search or the Settings view, closing them. A second click closes it. The compact layout's
// info block opens it too.
func TestNowViewZone(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	top := 36 - nowPlayingRows

	r.clickText(t, "Search artists", 0)
	r.clickText(t, "Mezzanine · 1998", top)
	assert.False(t, r.m.view.search.Showing())
	require.True(t, r.m.view.nowPlaying.Showing())

	r.clickText(t, "Massive Attack", top)
	assert.False(t, r.m.view.nowPlaying.Showing(), "a second click closes the view")

	r.clickText(t, "⚙ Settings", 0)
	r.click(t, artCol, top+1)
	assert.Nil(t, r.m.view.settings)
	assert.True(t, r.m.view.nowPlaying.Showing())

	compact := newMouseRig(t, 80, 24)
	compact.clickText(t, "Massive Attack", 24-compactPlayerRows)
	assert.True(t, compact.m.view.nowPlaying.Showing())
}

// TestQueueViewZone covers the next track at the right of the players: the Next label and the
// next track's rows open the Queue view, from the Now playing view too.
func TestQueueViewZone(t *testing.T) {
	t.Parallel()

	for _, size := range [][2]int{{120, 36}, {80, 24}} {
		r := newMouseRig(t, size[0], size[1])
		top := size[1] - compactPlayerRows
		if layout.For(size[0], size[1]) == layout.Full {
			top = size[1] - nowPlayingRows
		}

		r.clickText(t, "Dissolved Girl", top)
		r.clickText(t, "Next", top)
		assert.False(t, r.m.view.nowPlaying.Showing())
		assert.Equal(t, panelview.TabQueue, r.m.view.tab, "%dx%d", size[0], size[1])
	}
}

// TestMiniZones covers the mini players. The controls drive the controller, and the progress bar
// seeks. The up next rows take the cursor and play on a double-click. They scroll with the wheel.
// The shortest player shows the times in place of the bar, so it has nothing to seek.
func TestMiniZones(t *testing.T) {
	t.Parallel()

	// tests lists each mini size with how many up next rows it draws and whether it draws the
	// progress bar.
	tests := []struct {
		width, height, upNext int
		bar                   bool
	}{
		{width: 60, height: 12, upNext: 4, bar: true},
		{width: 37, height: 12, upNext: 4, bar: true},
		{width: 37, height: 8, upNext: 1, bar: true},
		{width: 37, height: 6, upNext: 0, bar: true},
		{width: 37, height: 5, upNext: 0, bar: false},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%dx%d", tt.width, tt.height), func(t *testing.T) {
			t.Parallel()

			r := newMouseRig(t, tt.width, tt.height)
			r.ctrl.EXPECT().Toggle(mock.Anything).Return(nil).Once()
			r.ctrl.EXPECT().Next(mock.Anything).Return(nil).Once()

			r.clickText(t, style.GlyphPauseLeft, 0)
			r.clickText(t, style.GlyphNext+style.GlyphNextBar, 0)

			if tt.bar {
				r.ctrl.EXPECT().Seek(mock.Anything, mock.AnythingOfType("time.Duration")).Return(nil).Once()
				r.clickText(t, style.GlyphKnob, 0)
			} else {
				for _, zone := range r.m.pointer.zones {
					assert.NotEqual(t, player.SeekZone{}, zone.Tag)
				}
			}

			if tt.upNext == 0 {
				return
			}

			if tt.upNext > 1 {
				col, row := r.cellOf(t, "Black Milk", 0)
				r.click(t, col, row)
				assert.Equal(t, 1, r.m.view.cursor)

				r.wheel(t, col, row, tea.MouseWheelDown)
				assert.Equal(t, 2, r.m.view.cursor)
			}

			id := r.m.state.UpNext()[0].ID
			r.ctrl.EXPECT().Jump(mock.Anything, id).Return(nil).Once()

			col, row := r.cellOf(t, "Man Next Door", 0)
			r.doubleClick(t, col, row)
			assert.Equal(t, 0, r.m.view.cursor)
		})
	}
}

// TestIdlePlayer covers the player with nothing current: the controls still take clicks, and no
// volume shows to scroll.
func TestIdlePlayer(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	drain(t, r.m, send(r.m, live.StateMsg(playback.State{})))

	r.ctrl.EXPECT().Toggle(mock.Anything).Return(nil).Once()
	r.clickText(t, style.GlyphPlay, 36-nowPlayingRows)

	for _, zone := range r.m.pointer.zones {
		assert.NotEqual(t, player.VolumeZone{}, zone.Tag)
	}
}

// TestModeIconClicks covers a click on either cell of the shuffle or repeat icon doing what s
// and r do, in the full layout and the compact one.
func TestModeIconClicks(t *testing.T) {
	t.Parallel()

	for _, size := range [][2]int{{120, 36}, {80, 24}} {
		r := newMouseRig(t, size[0], size[1])
		from := size[1] - nowPlayingRows

		r.ctrl.EXPECT().SetShuffle(mock.Anything, true).Return(nil).Once()
		r.ctrl.EXPECT().SetRepeat(mock.Anything, queue.RepeatOne).Return(nil).Once()

		col, row := r.cellOf(t, style.GlyphShuffle, from)
		r.click(t, col+1, row)

		col, row = r.cellOf(t, style.GlyphRepeat, from)
		r.click(t, col, row)
	}
}

// upNextTitleInset is how far the Up next panel's titles start from the inside of its left
// border, from the 200x50 board.
const upNextTitleInset = 3

// longQueue returns a playing queue of n three-minute tracks with the entry at current playing.
func longQueue(n, current int) playback.State {
	st := playback.State{Volume: 1, Status: playback.StatusPlaying}
	for i := range n {
		st.Queue = append(st.Queue, queue.Entry{ID: uint64(i + 1), Item: queue.Item{
			Title: "Track " + strconv.Itoa(i+1), Duration: designtest.MinSec(3, 0),
		}})
	}

	st.Current = st.Queue[current].ID

	return st
}

// TestUpNextPanelMouse covers the Up next panel of a 200-column window. A click on an entry plays
// nothing. A double-click plays it, as the Queue view's rows do. The wheel scrolls the entries of a
// queue longer than the panel a row a step.
func TestUpNextPanelMouse(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 200, 50)
	panel := 200 - upNextWidth
	next := r.m.state.UpNext()

	// The panel lists the queue from its first entry, the current one, so Black Milk is third.
	col, row := r.cellIn(t, "Black Milk", fullTop+3, panel)
	r.click(t, col, row)

	r.ctrl.EXPECT().Jump(mock.Anything, next[1].ID).Return(nil).Once()
	r.doubleClick(t, col, row)

	long := longQueue(80, 40)
	drain(t, r.m, send(r.m, live.StateMsg(long)))

	top := r.rows()[fullTop+1]
	require.Contains(t, top, "Track 36", "the panel follows the current entry")

	r.wheel(t, panel+upNextTitleInset+1, fullTop+1, tea.MouseWheelDown)
	assert.Contains(t, r.rows()[fullTop+1], "Track 37")

	r.wheel(t, panel+upNextTitleInset+1, fullTop+1, tea.MouseWheelUp)
	r.wheel(t, panel+upNextTitleInset+1, fullTop+1, tea.MouseWheelUp)
	assert.Contains(t, r.rows()[fullTop+1], "Track 35")
}

// TestNowViewUpNextMouse covers the Now playing view's up next list: a double-click on an entry
// plays it, as the Queue view's rows do.
func TestNowViewUpNextMouse(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	drain(t, r.m, send(r.m, keyRune('o')))
	require.True(t, r.m.view.nowPlaying.Showing())

	next := r.m.state.UpNext()
	col, row := r.cellOf(t, "Black Milk", fullTop)

	r.ctrl.EXPECT().Jump(mock.Anything, next[1].ID).Return(nil).Once()
	r.doubleClick(t, col, row)
}

// TestSortMenuZones covers the Albums sort menu's entries: the wheel over the menu moves its
// cursor, and a click on an order lists the albums in it and closes the menu.
func TestSortMenuZones(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	r.clickText(t, "Recently added", 0)
	require.True(t, r.m.view.albums.Menu())

	col, row := r.cellOf(t, "│ Year", 2)
	r.wheel(t, col+2, row, tea.MouseWheelDown)
	require.True(t, r.m.view.albums.Menu(), "the wheel leaves the menu open")

	r.click(t, col+2, row)
	assert.False(t, r.m.view.albums.Menu())
	assert.Equal(t, catalog.SortYear, r.local.queries[len(r.local.queries)-1].Sort)
}

// TestToastZones covers the toasts: a click dismisses the toast under it and leaves the others,
// and a place the stack does not hold changes nothing.
func TestToastZones(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	r.m.view.toasts.Push(ask.Error, "First", "the first body")
	r.m.view.toasts.Push(ask.Error, "Second", "the second body")
	r.m.keepZones()

	r.clickText(t, "the first body", 0)
	assert.Equal(t, []string{"Second"}, titlesOf(&r.m.view.toasts))

	r.m.view.toasts.Dismiss(3)
	r.m.view.toasts.Dismiss(-1)
	assert.Equal(t, []string{"Second"}, titlesOf(&r.m.view.toasts))

	r.clickText(t, "the second body", 0)
	assert.Empty(t, r.m.view.toasts.Shown())
}
