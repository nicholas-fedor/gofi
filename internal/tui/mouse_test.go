// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/help"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// gesture is what a board test does with the mouse over a zone.
type gesture int

// boardZone is one zone of the mouse zones board as a test reaches it: the text it shows, what
// the mouse does there, and what that must change.
type boardZone struct {
	// expect sets up the controller calls the gesture makes, or is nil.
	expect func(ctrl *mocks.MockControls)
	// check asserts what the gesture changed, or is nil when expect says it all.
	check func(r *mouseRig) bool
	// name names the zone.
	name string
	// text is the text the gesture lands on, looked for from row from down.
	text string
	// from is the first row the text is looked for on.
	from int
	// how is the gesture.
	how gesture
}

// The gestures of the board tests.
const (
	// click clicks the text.
	click gesture = iota
	// double double-clicks the text.
	double
	// wheelDown turns the wheel down over the text.
	wheelDown
	// wheelUp turns the wheel up over the text.
	wheelUp
)

// TestMouseSetting covers the ui.mouse setting. On, the view asks for the mouse in cell motion mode
// and a click acts. Off, the view leaves the mouse to the terminal. A click then changes nothing
// and no zones are kept.
func TestMouseSetting(t *testing.T) {
	t.Parallel()

	on := newMouseRig(t, 120, 36)
	assert.Equal(t, tea.MouseModeCellMotion, on.m.View().MouseMode)
	assert.NotEmpty(t, on.m.pointer.zones)

	off := newMouseRig(t, 120, 36)
	off.m.opts.Mouse = false

	drain(t, off.m, send(off.m, tea.WindowSizeMsg{Width: 120, Height: 36}))
	assert.Equal(t, tea.MouseModeNone, off.m.View().MouseMode)
	assert.Empty(t, off.m.pointer.zones)

	col, row := on.cellOf(t, "Dummy", 0)

	cmd := send(off.m, tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0})
	assert.Nil(t, cmd)
	assert.Zero(t, off.m.view.albums.Cursor(), "a click with the mouse off changes nothing")

	on.click(t, col, row)
	assert.Equal(t, 1, on.m.view.albums.Cursor(), "a click with the mouse on selects the row")
}

// TestViewKeepsFrame covers View rendering the frame the last update drew to keep its zones, which
// matches drawing it again. View draws a frame of its own when the update drew none. A model that
// opens again draws its first frame anew.
func TestViewKeepsFrame(t *testing.T) {
	t.Parallel()

	on := newMouseRig(t, 120, 36)
	require.NotNil(t, on.m.drawn, "the update kept the frame it drew")
	assert.Equal(t, on.m.frame().Render(), on.m.View().Content)

	on.m.Init()
	assert.Nil(t, on.m.drawn, "a model that opens again draws anew")
	assert.Equal(t, on.m.frame().Render(), on.m.View().Content)

	off := newMouseRig(t, 120, 36)
	off.m.opts.Mouse = false

	drain(t, off.m, send(off.m, tea.WindowSizeMsg{Width: 120, Height: 36}))
	assert.Nil(t, off.m.drawn, "with the mouse off and no sixel, the update draws no frame")
	assert.Equal(t, off.m.frame().Render(), off.m.View().Content)
}

// TestDoubleClick covers the double-click. A second click on the same row within 400 ms opens it,
// and a second click after that only selects. A click on another row in between keeps the next one
// from pairing.
func TestDoubleClick(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	col, row := r.cellOf(t, "Moon Safari", 0)

	r.click(t, col, row)
	r.clock.now = r.clock.now.Add(doubleClick + 1)
	r.press(t, col, row)
	assert.False(t, detailShows(&r.m.view), "a second click after 400 ms only selects")

	r.click(t, col, row)
	r.clock.now = r.clock.now.Add(clickQuick)
	r.press(t, col, row+1)
	r.clock.now = r.clock.now.Add(clickQuick)
	r.press(t, col, row)
	assert.False(t, detailShows(&r.m.view), "a click on another row in between keeps the clicks apart")

	r.clock.now = r.clock.now.Add(doubleClick)
	r.press(t, col, row)
	require.True(t, detailShows(&r.m.view), "a second click within 400 ms opens the album")
	assert.Equal(t, "Moon Safari", openedTitle(&r.m.view))
}

// TestOtherButtons covers the buttons that do not click: the right button and the middle button
// change nothing, and a release or motion with no drag does nothing.
func TestOtherButtons(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	col, row := r.cellOf(t, "Dummy", 0)

	for _, button := range []tea.MouseButton{tea.MouseRight, tea.MouseMiddle} {
		assert.Nil(t, send(r.m, tea.MouseClickMsg{X: col, Y: row, Button: button, Mod: 0}))
	}

	assert.Nil(t, send(r.m, tea.MouseReleaseMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0}))
	assert.Nil(t, send(r.m, tea.MouseMotionMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0}))
	assert.Nil(t, send(r.m, tea.MouseWheelMsg{X: col, Y: row, Button: tea.MouseWheelLeft, Mod: 0}))
	assert.Zero(t, r.m.view.albums.Cursor())
}

// TestMenuTakesClicks covers an open menu taking the mouse:
//   - a click outside it closes it without acting on what is under the pointer.
//   - a click on its border keeps it open.
//   - the wheel over it moves its cursor, and the wheel elsewhere does nothing.
//   - a click on an entry chooses it.
func TestMenuTakesClicks(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)

	r.clickText(t, "Local ▾", 1)
	require.True(t, r.m.view.albums.Menu())

	col, row := r.cellOf(t, "Kind of Blue", 0)
	r.click(t, col, row)
	assert.False(t, r.m.view.albums.Menu(), "a click outside the menu closes it")
	assert.Zero(t, r.m.view.albums.Cursor(), "and does not reach the row under it")

	r.clickText(t, "Local ▾", 1)
	r.wheel(t, col, row, tea.MouseWheelDown)
	assert.Zero(t, r.m.view.albums.Cursor(), "the wheel outside the menu does nothing")

	boxCol, boxRow := r.cellOf(t, "╭────────────────╮", 2)
	r.click(t, boxCol, boxRow)
	assert.True(t, r.m.view.albums.Menu(), "a click on the menu's border keeps it open")

	entryCol, entryRow := r.cellOf(t, "● server 1", 2)
	r.wheel(t, entryCol, entryRow, tea.MouseWheelDown)
	require.True(t, r.m.view.albums.Menu(), "the wheel over the menu keeps it open")

	r.click(t, entryCol+2, entryRow)
	assert.False(t, r.m.view.albums.Menu())
	assert.Equal(t, 1, activeIndex(r.m), "a click on an entry chooses it")
}

// TestHelpTakesClicks covers the help overlay. The header's hint opens it, and the wheel does
// nothing while it shows. A click anywhere closes it without reaching what is under it.
func TestHelpTakesClicks(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)

	r.clickText(t, "help", 0)
	require.True(t, r.m.view.help.Open)

	col, row := 60, 32
	assert.Equal(t, help.CloseZone{}, r.tagAt(col, row), "the overlay covers the player too")

	r.wheel(t, col, row, tea.MouseWheelUp)
	r.click(t, col, row)
	assert.False(t, r.m.view.help.Open)
}

// TestBoardZonesFull covers every zone of the mouse zones board at 120x36, by clicking or
// scrolling it on the full layout of the Albums board.
func TestBoardZonesFull(t *testing.T) {
	t.Parallel()

	zones := append(commonZones(36-nowPlayingRows), []boardZone{
		{name: "view nav sources", text: "SOURCES", check: onTab(panelview.TabSources)},
		{name: "view nav artists", text: "♫ Artists", check: onTab(panelview.TabArtists)},
		{name: "view nav tracks", text: "♪ Tracks", check: onTab(panelview.TabTracks)},
		{name: "view nav queue", text: "≡ Queue", check: onTab(panelview.TabQueue)},
		{name: "view nav radio", text: "◎ Radio", check: onTab(panelview.TabRadio)},
		{name: "source row", text: "server 1", check: func(r *mouseRig) bool { return activeIndex(r.m) == 1 }},
		{name: "settings", text: "⚙ Settings", check: func(r *mouseRig) bool { return r.m.view.settings != nil }},
	}...)

	runBoardZones(t, 120, 36, zones)
}

// TestBoardZonesCompact covers the same zones on the compact layout at 80x24, which has the tab
// strip in place of the sidebar and no cover art.
func TestBoardZonesCompact(t *testing.T) {
	t.Parallel()

	zones := commonZones(24 - compactPlayerRows)
	for _, each := range panelview.AllTabs() {
		zones = append(zones, boardZone{name: "tab " + titleOf(each), text: each.Key() + " " + titleOf(each), check: onTab(each)})
	}

	runBoardZones(t, 80, 24, zones)
}

// TestColumnSortZones covers the column titles at both layouts: Album, Artist and Year list the
// albums in their order, as the sort menu does.
func TestColumnSortZones(t *testing.T) {
	t.Parallel()

	for _, size := range [][2]int{{120, 36}, {80, 24}} {
		for _, each := range []struct {
			title string
			order catalog.AlbumSort
		}{{"Album", catalog.SortName}, {"Artist", catalog.SortArtist}, {"Year", catalog.SortYear}} {
			r := newMouseRig(t, size[0], size[1])
			_, header := r.cellOf(t, "Length", 0)
			col, row := r.cellIn(t, each.title, header, layout.MainPanel(size[0], size[1]).Col)

			r.click(t, col, row)
			require.NotEmpty(t, r.local.queries)
			assert.Equal(t, each.order, r.local.queries[len(r.local.queries)-1].Sort, "%s at %dx%d", each.title, size[0], size[1])
			assert.Equal(t, each.order, r.m.view.albums.Order())
		}
	}
}

// runBoardZones runs each zone of a table on a rig of its own at a window size.
func runBoardZones(t *testing.T, width, height int, zones []boardZone) {
	t.Helper()

	for _, tt := range zones {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := newMouseRig(t, width, height)
			if tt.expect != nil {
				tt.expect(r.ctrl)
			}

			col, row := r.cellOf(t, tt.text, tt.from)

			switch tt.how {
			case click:
				r.click(t, col, row)
			case double:
				r.doubleClick(t, col, row)
			case wheelDown:
				r.wheel(t, col, row, tea.MouseWheelDown)
			case wheelUp:
				r.wheel(t, col, row, tea.MouseWheelUp)
			default:
				require.Failf(t, "no such gesture", "%d", tt.how)
			}

			if tt.check != nil {
				assert.True(t, tt.check(r), "%s at %dx%d", tt.name, width, height)
			}
		})
	}
}

// commonZones returns the zones both layouts draw, the player's from its first row on.
func commonZones(player int) []boardZone {
	return []boardZone{
		{name: "search", text: "Search artists", check: func(r *mouseRig) bool { return r.m.view.search.Showing() && r.m.view.search.Typing() }},
		{name: "help", text: "help", check: func(r *mouseRig) bool { return r.m.view.help.Open }},
		{name: "grid", text: "▦ Grid", check: func(r *mouseRig) bool { return r.m.view.albums.GridOn() }},
		{name: "list", text: "≡ List", check: func(r *mouseRig) bool { return !r.m.view.albums.GridOn() }},
		{name: "source picker", text: "Local ▾", check: func(r *mouseRig) bool { return r.m.view.albums.Menu() }},
		{name: "sort menu", text: "Recently added", check: func(r *mouseRig) bool { return r.m.view.albums.Menu() }},
		{name: "row click", text: "Dummy", check: func(r *mouseRig) bool { return r.m.view.albums.Cursor() == 1 }},
		{name: "row double-click", text: "Dummy", how: double, check: func(r *mouseRig) bool {
			return detailShows(&r.m.view) && openedTitle(&r.m.view) == "Dummy"
		}},
		{name: "row wheel", text: "Dummy", how: wheelDown, check: func(r *mouseRig) bool { return r.m.view.albums.Cursor() == 1 }},
		{name: "now playing view", text: "Dissolved Girl", from: player, check: func(r *mouseRig) bool {
			return r.m.view.nowPlaying.Showing()
		}},
		{name: "queue", text: "Man Next Door", from: player, check: onTab(panelview.TabQueue)},
		{name: "shuffle", text: style.GlyphShuffle, from: player, expect: func(ctrl *mocks.MockControls) {
			ctrl.EXPECT().SetShuffle(mock.Anything, true).Return(nil).Once()
		}},
		{name: "prev track", text: style.GlyphPrevBar + style.GlyphPrev, from: player, expect: func(ctrl *mocks.MockControls) {
			ctrl.EXPECT().Prev(mock.Anything).Return(nil).Once()
		}},
		{name: "play / pause", text: style.GlyphPauseLeft, from: player, expect: func(ctrl *mocks.MockControls) {
			ctrl.EXPECT().Toggle(mock.Anything).Return(nil).Once()
		}},
		{name: "next track", text: style.GlyphNext + style.GlyphNextBar, from: player, expect: func(ctrl *mocks.MockControls) {
			ctrl.EXPECT().Next(mock.Anything).Return(nil).Once()
		}},
		{name: "repeat", text: style.GlyphRepeat, from: player, expect: func(ctrl *mocks.MockControls) {
			ctrl.EXPECT().SetRepeat(mock.Anything, queue.RepeatOne).Return(nil).Once()
		}},
		{name: "volume", text: "♪ 72%", from: player, how: wheelUp, expect: func(ctrl *mocks.MockControls) {
			ctrl.EXPECT().SetVolume(mock.Anything, volumeNear(0.77)).Return(nil).Once()
		}},
		{name: "seek", text: style.GlyphFill, from: player, expect: func(ctrl *mocks.MockControls) {
			ctrl.EXPECT().Seek(mock.Anything, time.Duration(0)).Return(nil).Once()
		}},
	}
}

// onTab returns the check that a view is open.
func onTab(want panelview.TabNumber) func(r *mouseRig) bool {
	return func(r *mouseRig) bool { return r.m.view.tab == want && !tabHidden(&r.m.view) }
}

// TestOtherPickers covers the source pickers of the Artists and Tracks views, which open the
// source menu, and the Tracks view's sort, which opens nothing while gofi keeps no favorites.
func TestOtherPickers(t *testing.T) {
	t.Parallel()

	r := rigOver(t, 120, 36, library.ArtistsBoard(), nil)

	r.clickText(t, "♫ Artists", 0)
	r.clickText(t, "Local ▾", 0)
	assert.True(t, r.m.view.artists.Menu(), "the Artists view's picker")

	tracks := rigOver(t, 120, 36, &library.TracksBrowser{
		Browser: listingBrowser("local", 30, 30), Err: nil, Listing: library.BoardTracks(), Queries: nil,
		Total: library.TracksTotal,
	}, nil)

	tracks.clickText(t, "♪ Tracks", 0)
	require.Equal(t, panelview.TabTracks, tracks.m.view.tab)

	col, row := tracks.cellOf(t, "Artist"+style.MenuArrow, 0)
	tracks.click(t, col, row)
	assert.False(t, tracks.m.view.tracks.Menu(), "the Tracks view's sort opens nothing")

	tracks.clickText(t, "Local ▾", 0)
	assert.True(t, tracks.m.view.tracks.Menu(), "the Tracks view's picker")
}
