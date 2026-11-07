// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/chrome"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/live"
	tuiview "github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/queue"
)

// Cells of the full layout the focus tests read.
const (
	// mainCol is the main panel's left border, right of the sidebar.
	mainCol = layout.SidebarWidth
	// radioRow is the sidebar's Radio row, the fifth view.
	radioRow = 6
	// albumsRow is the sidebar's Albums row, the second view.
	albumsRow = 3
)

// shiftTab is shift+tab as a terminal reports it.
var shiftTab = tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}

// focusRig returns a mouse rig at a window size playing the history state, whose queue of 18
// plays its sixth entry.
func focusRig(t *testing.T, width, height int) *mouseRig {
	t.Helper()

	rig := newMouseRig(t, width, height)
	drain(t, rig.m, send(rig.m, live.StateMsg(designtest.HistoryState())))

	return rig
}

// TestFocusOrder covers the panels tab moves through at each layout: the sidebar and the main
// panel in the full layout, then the Up next panel where it shows, and the main panel alone in
// the compact and mini layouts.
func TestFocusOrder(t *testing.T) {
	t.Parallel()

	// tests lists each window size with its panels, from the left.
	tests := []struct {
		want          []panelFocus
		width, height int
	}{
		{width: 120, height: 36, want: []panelFocus{focusSidebar, focusMain}},
		{width: 179, height: 40, want: []panelFocus{focusSidebar, focusMain}},
		{width: 200, height: 50, want: []panelFocus{focusSidebar, focusMain, focusUpNext}},
		{width: 80, height: 24, want: []panelFocus{focusMain}},
		{width: 60, height: 12, want: []panelFocus{focusMain}},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%dx%d", tt.width, tt.height), func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, focusOrder(tt.width, tt.height))
		})
	}
}

// TestTabMovesFocus covers tab and shift+tab:
//   - they move the focus along the panels and around.
//   - the sidebar's cursor starts on the open view's row.
//   - tab does nothing in the compact layout, whose frame stays as it was.
func TestTabMovesFocus(t *testing.T) {
	t.Parallel()

	// tests lists each window size with the panel each key press leaves the focus on.
	tests := []struct {
		keys          []tea.KeyPressMsg
		want          []panelFocus
		width, height int
	}{
		{
			width: 120, height: 36, keys: []tea.KeyPressMsg{keyCode(tea.KeyTab), keyCode(tea.KeyTab), shiftTab, shiftTab},
			want: []panelFocus{focusSidebar, focusMain, focusSidebar, focusMain},
		},
		{
			width: 200, height: 50,
			keys: []tea.KeyPressMsg{keyCode(tea.KeyTab), keyCode(tea.KeyTab), keyCode(tea.KeyTab), shiftTab},
			want: []panelFocus{focusUpNext, focusSidebar, focusMain, focusSidebar},
		},
		{
			width: 80, height: 24, keys: []tea.KeyPressMsg{keyCode(tea.KeyTab), shiftTab},
			want: []panelFocus{focusMain, focusMain},
		},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%dx%d", tt.width, tt.height), func(t *testing.T) {
			t.Parallel()

			rig := focusRig(t, tt.width, tt.height)
			before := rig.m.frame().Render()

			for i, key := range tt.keys {
				pressAndLoad(t, rig.m, key)
				assert.Equal(t, tt.want[i], rig.m.view.focus, "after key %d", i)

				if rig.m.view.focus == focusSidebar {
					assert.Equal(t, 1, rig.m.view.sidebar, "the cursor starts on the Albums row")
				}
			}

			if tt.width < layout.FullMinWidth {
				assert.Equal(t, before, rig.m.frame().Render(), "tab changes nothing in the compact layout")
			}
		})
	}
}

// TestSidebarFocusKeys covers the keys of the sidebar while it has focus. j and k move its cursor.
// enter acts as a click on the row does:
//   - it opens the Queue view and the Settings view.
//   - it makes a source active.
//   - it opens the add source menu, which takes the focus to the main panel.
//
// Other keys go on to the open view, and the sidebar keeps the focus.
func TestSidebarFocusKeys(t *testing.T) {
	t.Parallel()

	rig := focusRig(t, 120, 36)
	vw := &rig.m.view

	pressAndLoad(t, rig.m, keyCode(tea.KeyTab))
	pressAndLoad(t, rig.m, keyRune('j'))
	pressAndLoad(t, rig.m, keyCode(tea.KeyDown))
	pressAndLoad(t, rig.m, keyRune('j'))
	assert.Equal(t, 4, vw.sidebar, "past Playlists, which follows Tracks")

	pressAndLoad(t, rig.m, keyCode(tea.KeyEnter))
	assert.Equal(t, tabQueue, vw.tab, "enter opens the Queue view")
	assert.Equal(t, focusSidebar, vw.focus, "the sidebar keeps the focus")

	// The views, then Local and server 1, then the add source row and Settings.
	pressAndLoad(t, rig.m, keyRune('G'))
	assert.Equal(t, len(tabs())+3, vw.sidebar)

	pressAndLoad(t, rig.m, keyCode(tea.KeyEnter))
	require.NotNil(t, vw.settings, "enter on Settings opens the Settings view")

	pressAndLoad(t, rig.m, keyRune('k'))
	pressAndLoad(t, rig.m, keyRune('k'))
	pressAndLoad(t, rig.m, keyCode(tea.KeyEnter))
	assert.Equal(t, 1, activeIndex(rig.m.lineup), "enter on a source makes it active")

	pressAndLoad(t, rig.m, keyRune('j'))
	pressAndLoad(t, rig.m, keyCode(tea.KeyEnter))
	assert.Equal(t, tabSources, vw.tab, "the add source row opens the Sources view")
	assert.True(t, vw.sources.MenuOpen())
	assert.Equal(t, focusMain, vw.focus, "the menu takes the focus to the main panel")

	pressAndLoad(t, rig.m, keyCode(tea.KeyEscape))
	pressAndLoad(t, rig.m, keyCode(tea.KeyTab))
	assert.Equal(t, len(tabs())-1, vw.sidebar, "the cursor starts on the SOURCES header of the open view")

	rig.ctrl.EXPECT().Toggle(mock.Anything).Return(nil).Once()
	pressAndLoad(t, rig.m, keyRune(' '))
	assert.Equal(t, focusSidebar, vw.focus, "the playback keys go on with the sidebar in focus")
}

// TestSidebarFocusLook covers the sidebar focus board's styles at 120x36 and 200x50:
//   - the sidebar's border in border-focus, with its title bold in the accent.
//   - the main panel's border in border, with its title bold in text-muted.
//   - the cursor's row in the selection colors without the marker.
//   - the open view's row with the marker.
//   - the main panel's cursor in its own colors.
//
// The Up next panel keeps the colors of a panel without focus.
func TestSidebarFocusLook(t *testing.T) {
	t.Parallel()

	for _, size := range [][2]int{{120, 36}, {200, 50}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			t.Parallel()

			pal := designtest.Palette(t)
			st := designtest.HistoryState()
			vw := designView(t, "albums-120x36-sidebar-focus.txt")
			cv := render(size[0], size[1], &st, &vw, pal)
			selected := pal.Style(theme.SelectionFg, theme.SelectionBg, false)

			assert.Equal(t, pal.Style(theme.BorderFocus, theme.Surface, false), cv.StyleAt(0, fullTop))
			assert.Equal(t, pal.Style(theme.Accent, theme.Surface, true), cv.StyleAt(layout.Margin+1, fullTop))
			assert.Equal(t, pal.Style(theme.Border, theme.Background, false), cv.StyleAt(mainCol, fullTop))
			assert.Equal(t, pal.Style(theme.TextMuted, theme.Background, true), cv.StyleAt(mainCol+layout.Margin+1, fullTop))

			assert.Equal(t, selected, cv.StyleAt(1, radioRow), "no marker on the cursor's row")
			assert.Equal(t, selected, cv.StyleAt(sidebarIconInset+1, radioRow))
			assert.Equal(t, pal.Style(theme.SelectionFg, theme.SelectionBg, true), cv.StyleAt(sidebarNameInset+1, radioRow))
			assert.Equal(t, pal.Style(theme.Accent, theme.SelectionBg, false), cv.StyleAt(1, albumsRow), "the open view's marker")

			assert.Equal(t, pal.Theme.Color(theme.SelectionBg), cv.StyleAt(mainCol+2, radioRow).BG,
				"the main panel's cursor keeps its colors")

			if layout.ShowsUpNext(size[0], size[1]) {
				assert.Equal(t, pal.Style(theme.Border, theme.Surface, false), cv.StyleAt(size[0]-upNextWidth, fullTop))
			}
		})
	}
}

// TestSourcesCardKeepsFocus covers the Sources view's focused card, its cursor, keeping the
// focus colors while the sidebar has the focus and the panel's own border loses them.
func TestSourcesCardKeepsFocus(t *testing.T) {
	t.Parallel()

	rig := focusRig(t, 120, 36)
	pressAndLoad(t, rig.m, tabPress(tabSources))
	pressAndLoad(t, rig.m, keyCode(tea.KeyTab))

	cv := rig.m.frame()
	pal := &rig.m.palette
	_, card := rig.cellOf(t, "╭─ "+localName, fullTop)

	assert.Equal(t, pal.Style(theme.Border, theme.Background, false), cv.StyleAt(mainCol, fullTop))
	assert.Equal(t, pal.Style(theme.BorderFocus, theme.Background, false), cv.StyleAt(mainCol+1, card))
}

// TestUpNextFocus covers the Up next panel with focus at 200x50:
//   - its border in border-focus, with its title bold in the accent.
//   - the cursor on the current entry in the selection colors.
//   - j moving the cursor.
//   - enter playing the entry under it and x removing it, as the Queue view does.
//   - G scrolling the panel to the last entry.
func TestUpNextFocus(t *testing.T) {
	t.Parallel()

	rig := focusRig(t, 200, 50)
	st := designtest.HistoryState()
	panel := 200 - upNextWidth
	playing := st.Index()

	pressAndLoad(t, rig.m, keyCode(tea.KeyTab))
	require.Equal(t, focusUpNext, rig.m.view.focus)

	cv, pal := rig.m.frame(), &rig.m.palette
	assert.Equal(t, pal.Style(theme.BorderFocus, theme.Surface, false), cv.StyleAt(panel, fullTop))
	assert.Equal(t, pal.Style(theme.Accent, theme.Surface, true), cv.StyleAt(panel+layout.Margin+1, fullTop))
	assert.Equal(t, pal.Style(theme.SelectionFg, theme.SelectionBg, true),
		cv.StyleAt(panel+1+upNextTitleInset, fullTop+1+playing), "the cursor starts on the current entry")
	assert.Equal(t, pal.Style(theme.Border, theme.Background, false), cv.StyleAt(mainCol, fullTop))

	pressAndLoad(t, rig.m, keyRune('j'))

	next := st.Queue[playing+1].ID
	rig.ctrl.EXPECT().Jump(mock.Anything, next).Return(nil).Once()
	pressAndLoad(t, rig.m, keyCode(tea.KeyEnter))

	rig.ctrl.EXPECT().Remove(mock.Anything, next).Return(nil).Once()
	pressAndLoad(t, rig.m, keyRune('x'))

	// The low window's panel shows 19 of the 36 entries the queue holds twice over.
	long := designtest.HistoryState()
	for i := range st.Queue {
		entry := st.Queue[i]
		entry.ID, entry.Item.Title = uint64(len(long.Queue)+1), fmt.Sprintf("Encore %d", i+1)
		long.Queue = append(long.Queue, entry)
	}

	small := newMouseRig(t, 200, layout.FullMinHeight)
	drain(t, small.m, send(small.m, live.StateMsg(long)))
	pressAndLoad(t, small.m, keyCode(tea.KeyTab))
	pressAndLoad(t, small.m, keyRune('G'))

	rows := small.rows()
	require.Less(t, upNextRows(layout.FullMinHeight), len(long.Queue))
	assert.Contains(t, rows[fullTop+upNextRows(layout.FullMinHeight)], "Encore 18", "the panel scrolls to the cursor")
}

// TestKeepFocus covers the focus going back to the main panel when the Search view, a menu or
// the remove dialog takes the keys over it, and when the window loses the panel with focus.
func TestKeepFocus(t *testing.T) {
	t.Parallel()

	// tests lists a window size, the keys that take the focus away from the main panel, and the
	// change that gives it back.
	tests := []struct {
		back          tea.Msg
		name          string
		focus         int
		width, height int
	}{
		{name: "search", width: 120, height: 36, focus: 1, back: keyRune('/')},
		{name: "source menu", width: 120, height: 36, focus: 1, back: tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl}},
		{name: "compact", width: 120, height: 36, focus: 1, back: tea.WindowSizeMsg{Width: 80, Height: 24}},
		{name: "no up next", width: 200, height: 50, focus: 1, back: tea.WindowSizeMsg{Width: 120, Height: 36}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rig := focusRig(t, tt.width, tt.height)

			for range tt.focus {
				pressAndLoad(t, rig.m, keyCode(tea.KeyTab))
			}

			require.NotEqual(t, focusMain, rig.m.view.focus)

			drain(t, rig.m, send(rig.m, tt.back))
			assert.Equal(t, focusMain, rig.m.view.focus)
		})
	}

	rig := focusRig(t, 120, 36)
	pressAndLoad(t, rig.m, tabPress(tabSources))
	pressAndLoad(t, rig.m, keyRune('j'))
	pressAndLoad(t, rig.m, keyCode(tea.KeyTab))
	pressAndLoad(t, rig.m, keyRune('x'))
	assert.True(t, rig.m.view.sources.Removing(), "x goes on to the Sources view")
	assert.Equal(t, focusMain, rig.m.view.focus, "the remove dialog takes the focus")
}

// TestSidebarTargets covers the rows the sidebar's cursor stops on: every view, the sources and
// the add source row as far as the room reaches, and Settings, with each row's zone on the
// sidebar the full layout draws.
func TestSidebarTargets(t *testing.T) {
	t.Parallel()

	vw := designView(t, "albums-120x36-playing.txt")
	views := len(tabs())

	assert.Len(t, sidebarTargets(&vw, 0), views+1, "no room leaves the views and Settings")
	assert.Equal(t, []any{chrome.SourceZone{Index: 0}, chrome.SourceZone{Index: 1}, chrome.SettingsZone{}}, sidebarTargets(&vw, 2)[views:])
	assert.Equal(t, chrome.AddSourceZone{}, sidebarTargets(&vw, len(vw.lineup)+1)[views+len(vw.lineup)])

	rig := focusRig(t, 120, 36)
	targets := rig.m.sidebarRows()
	require.Len(t, targets, views+len(rig.m.view.lineup)+2)

	for _, target := range targets {
		col, row := rig.cellOfTag(t, target)
		assert.Less(t, col, layout.SidebarWidth, "%#v is on the sidebar at row %d", target, row)
	}
}

// TestUpNextFocusEmpty covers the Up next panel with focus over an empty queue, which shows the
// focus colors with no cursor row to draw.
func TestUpNextFocusEmpty(t *testing.T) {
	t.Parallel()

	st := playback.State{}
	pal := designtest.Palette(t)
	vw := designView(t, "albums-200x50-playing.txt")

	vw.focus, vw.nextList = focusUpNext, queue.New(&tuiview.Runtime{Player: nil, Call: nil, State: nil, Gone: nil})

	cv := render(200, 50, &st, &vw, pal)
	assert.Equal(t, pal.Style(theme.BorderFocus, theme.Surface, false), cv.StyleAt(200-upNextWidth, fullTop),
		"an empty queue still shows the focus")
}
