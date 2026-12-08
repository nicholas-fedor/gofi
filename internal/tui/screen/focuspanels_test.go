// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package screen_test

import (
	"fmt"
	"strings"
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// TestSourcesCardKeepsFocus covers the Sources view's focused card, which is its cursor. The card
// keeps the focus colors while the sidebar has the focus and the panel's own border loses them.
func TestSourcesCardKeepsFocus(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := focusRig(t, 120, 36)
		r.Press(panelview.TabSources.Key(), "tab")

		pal, rows := designtest.Palette(t), r.Rows()
		_, card := r.cellOf(t, "╭─ Local", fullTop)

		assert.Equal(t, designtest.SGR(pal.Style(theme.Border, theme.Background, false)),
			designtest.CellStyle(t, rows[fullTop], mainCol))
		assert.Equal(t, designtest.SGR(pal.Style(theme.BorderFocus, theme.Background, false)),
			designtest.CellStyle(t, rows[card], mainCol+1))
	})
}

// TestUpNextFocus covers the Up next panel with focus at 200x50:
//   - its border in border-focus, with its title bold in the accent.
//   - the cursor on the current entry in the selection colors.
//   - j moving the cursor.
//   - enter playing the entry under it and x removing it, as the Queue view does.
//   - G scrolling the panel to the last entry.
func TestUpNextFocus(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := focusRig(t, 200, 50)
		st := designtest.HistoryState()
		area := 200 - upNextWidth
		playing := st.Index()

		r.Press("tab")
		require.Equal(t, focusUpNext, focused(t, r.Rig, 200, 50))

		pal, rows := designtest.Palette(t), r.Rows()
		styleAt := func(col, row int) string { return designtest.CellStyle(t, rows[row], col) }

		assert.Equal(t, designtest.SGR(pal.Style(theme.BorderFocus, theme.Surface, false)), styleAt(area, fullTop))
		assert.Equal(t, designtest.SGR(pal.Style(theme.Accent, theme.Surface, true)),
			styleAt(area+layout.Margin+1, fullTop))
		assert.Equal(t, designtest.SGR(pal.Style(theme.SelectionFg, theme.SelectionBg, true)),
			styleAt(area+1+upNextTitleInset, fullTop+1+playing), "the cursor starts on the current entry")
		assert.Equal(t, designtest.SGR(pal.Style(theme.Border, theme.Background, false)), styleAt(mainCol, fullTop))

		r.Press("j")

		next := st.Queue[playing+1].ID
		r.Ctrl.EXPECT().Jump(mock.Anything, next).Return(nil).Once()
		r.Press("enter")

		r.Ctrl.EXPECT().Remove(mock.Anything, next).Return(nil).Once()
		r.Press("x")

		// The low window's panel shows 19 of the 36 entries the queue holds twice over.
		long := designtest.HistoryState()
		for i := range st.Queue {
			entry := st.Queue[i]
			entry.ID, entry.Item.Title = uint64(len(long.Queue)+1), fmt.Sprintf("Encore %d", i+1)
			long.Queue = append(long.Queue, entry)
		}

		small := newMouseRig(t, 200, layout.FullMinHeight)
		small.Send(live.StateMsg(long))
		small.Press("tab", "G")

		// The panel shows 19 entries, so the cursor's entry is on the last row of the panel.
		lines, entries := small.Lines(), 19
		require.Less(t, entries, len(long.Queue))
		assert.Contains(t, lines[fullTop+entries], "Encore 18", "the panel scrolls to the cursor")
	})
}

// TestKeepFocus covers the focus going back to the main panel when the Search view, a menu or
// the remove dialog takes the keys over it, and when the window loses the panel with focus.
//
// While the remove dialog shows, no panel's border shows the focus, and the main panel's shows it
// once the dialog closes.
func TestKeepFocus(t *testing.T) {
	t.Parallel()

	// tests lists a window size, the keys that take the focus away from the main panel, and the
	// key or the window size that gives it back. The window size the test reads the focus at is
	// the one the change leaves.
	tests := []struct {
		back          tea.Msg
		name          string
		key           string
		focus         int
		width, height int
		backW, backH  int
	}{
		{name: "search", width: 120, height: 36, focus: 1, key: "/", backW: 120, backH: 36},
		{name: "source menu", width: 120, height: 36, focus: 1, key: "ctrl+s", backW: 120, backH: 36},
		{
			name: "compact", width: 120, height: 36, focus: 1, back: tea.WindowSizeMsg{Width: 80, Height: 24},
			backW: 80, backH: 24,
		},
		{
			name: "no up next", width: 200, height: 50, focus: 1, back: tea.WindowSizeMsg{Width: 120, Height: 36},
			backW: 120, backH: 36,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				r := focusRig(t, tt.width, tt.height)

				for range tt.focus {
					r.Press("tab")
				}

				require.NotEqual(t, focusMain, focused(t, r.Rig, tt.width, tt.height))

				if tt.key != "" {
					r.Press(tt.key)
				} else {
					r.Send(tt.back)
				}
				assert.Equal(t, focusMain, focused(t, r.Rig, tt.backW, tt.backH))
			})
		})
	}

	synctest.Test(t, func(t *testing.T) {
		r := focusRig(t, 120, 36)
		r.Press(panelview.TabSources.Key(), "j", "tab", "x")
		assert.Contains(t, r.Frame(), "Remove server 1", "x goes on to the Sources view")
		assert.Empty(t, focused(t, r.Rig, 120, 36), "the remove dialog takes the focus from the sidebar")

		r.Press("esc")
		assert.Equal(t, focusMain, focused(t, r.Rig, 120, 36), "and leaves it with the main panel")
	})
}

// TestSidebarFocusOverSettings covers tab from the Settings view, which hands the sidebar the focus
// with its cursor on the Settings row.
//
// From there k moves the cursor to the add source row above.
func TestSidebarFocusOverSettings(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := focusRig(t, 120, 36)

		r.Press(",", "tab")
		require.Equal(t, focusSidebar, focused(t, r.Rig, 120, 36))
		assert.Equal(t, -1, sidebarCursor(t, r.Rig), "the cursor rests on the marked Settings row")

		r.Press("k")

		_, add := r.Cell("+ Add source")
		assert.Equal(t, add, sidebarCursor(t, r.Rig), "k moves it to the row above Settings")
	})
}

// TestMenuKeepsTabFromFocus covers tab while a source menu is open in a 200-column window.
//
// The menu takes the key, and the focus does not move to the Up next panel. That panel still shows
// the entries its wheel scrolled to and does not return to the current entry.
func TestMenuKeepsTabFromFocus(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newMouseRig(t, 200, 50)
		panel := 200 - upNextWidth

		r.Send(live.StateMsg(longQueue(200, 150)))

		// The wheel scrolls the panel up until the current entry, Track 151, is out of sight.
		for range 60 {
			r.Wheel(panel+upNextTitleInset+1, fullTop+1, tea.MouseWheelUp)
		}

		// upNext returns the Up next panel's rows, from the right edge of the main panel.
		upNext := func() []string {
			rows := make([]string, 0, len(r.Lines()))
			for _, line := range r.Lines() {
				rows = append(rows, string([]rune(line)[panel:]))
			}

			return rows
		}

		require.NotContains(t, strings.Join(upNext(), "\n"), "Track 151", "the wheel scrolled the current entry away")

		r.Press("ctrl+s")
		require.True(t, menuShows(r.Rig))

		scrolled := upNext()

		r.Press("tab")
		assert.True(t, menuShows(r.Rig), "the menu keeps the key")
		assert.Equal(t, scrolled, upNext(), "the Up next panel stays where the wheel left it")
	})
}
