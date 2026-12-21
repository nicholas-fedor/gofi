// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package screen_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// The panels that take the focus.
const (
	// focusSidebar names the sidebar.
	focusSidebar = "sidebar"
	// focusMain is the main panel.
	focusMain = "main"
	// focusUpNext is the Up next panel.
	focusUpNext = "up next"
)

// mainCol is the main panel's left border in the full layout, right of the sidebar.
const mainCol = layout.SidebarWidth

// focusRig returns a mouse rig at a window size playing the history state. The sixth entry of its
// queue of 18 plays.
//
// It is called inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - *mouseRig: the rig.
func focusRig(t *testing.T, width, height int) *mouseRig {
	t.Helper()

	r := newMouseRig(t, width, height)
	r.Send(live.StateMsg(designtest.HistoryState()))

	return r
}

// TestPressFocus covers a press of the mouse giving the focus to the panel it hits at 200x50:
//   - a press on an entry of the Up next panel focuses the panel with its cursor on the entry, so x
//     removes that entry.
//   - a press on the sidebar or the player leaves the focus where it is.
//   - a press on the main panel gives the focus back to it.
//   - a press that closes the help overlay leaves the focus where it is.
func TestPressFocus(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := focusRig(t, 200, 50)
		st := designtest.HistoryState()
		main := layout.MainPanel(200, 50)
		at := st.Index() + 2

		r.ClickAlone(200-upNextWidth+1+upNextTitleInset, fullTop+1+at)
		require.Equal(t, focusUpNext, focused(t, r.Rig, 200, 50))

		r.Ctrl.EXPECT().Remove(mock.Anything, st.Queue[at].ID).Return(nil).Once()
		r.Press("x")

		r.ClickAlone(1, main.Row+main.Height-2)
		r.ClickAlone(main.Col, 50-1)
		assert.Equal(t, focusUpNext, focused(t, r.Rig, 200, 50), "the sidebar and the player keep it")

		r.ClickAlone(main.Col+main.Width/2, main.Row+main.Height-2)
		assert.Equal(t, focusMain, focused(t, r.Rig, 200, 50))

		r.Press("?")
		r.ClickAlone(200-upNextWidth/2, main.Row+main.Height-2)
		assert.Equal(t, focusMain, focused(t, r.Rig, 200, 50), "the press closes the help")
	})
}

// focused returns the panels whose top left corner shows in the focus border color.
//
// The sidebar and the Up next panel show it over their surface, and the main panel over the
// background.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - string: the panels, joined by commas, or "" when none shows the focus.
func focused(t *testing.T, r *rig.Rig, width, height int) string {
	t.Helper()

	pal, rows := designtest.Palette(t), r.Rows()
	corner := func(col, row int, ground theme.Token) bool {
		return designtest.CellStyle(t, rows[row], col) == designtest.SGR(pal.Style(theme.BorderFocus, ground, false))
	}

	var panels []string

	if layout.For(width, height) == layout.Full && corner(0, fullTop, theme.Surface) {
		panels = append(panels, focusSidebar)
	}

	if main := layout.MainPanel(width, height); corner(main.Col, main.Row, theme.Background) {
		panels = append(panels, focusMain)
	}

	if layout.ShowsUpNext(width, height) && corner(width-upNextWidth, fullTop, theme.Surface) {
		panels = append(panels, focusUpNext)
	}

	return strings.Join(panels, ",")
}

// sidebarCursor returns the sidebar's row under the cursor while the cursor rests on a row without
// a marker, or -1 when the frame shows no such row in the selection colors.
//
// The marker shows on the open view's row and on the active source's row, which show in the
// selection colors whether the cursor rests on them or not.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//
// Returns:
//   - int: the row.
func sidebarCursor(t *testing.T, r *rig.Rig) int {
	t.Helper()

	cursor := designtest.SGR(designtest.Palette(t).Style(theme.SelectionFg, theme.SelectionBg, false))
	rows, lines := r.Rows(), r.Lines()

	for row := fullTop + 1; row < len(rows); row++ {
		if designtest.CellStyle(t, rows[row], 2) == cursor && []rune(lines[row])[1] != '▎' {
			return row
		}
	}

	return -1
}

// cursorOnMarked reports whether the sidebar's cursor rests on the marked row above the row of
// below.
//
// It moves the cursor down a row and back to tell, since a marked row shows the same with the
// cursor or without it.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - below: the text of the row under the marked row.
//
// Returns:
//   - bool: whether the cursor rests there.
func cursorOnMarked(t *testing.T, r *rig.Rig, below string) bool {
	t.Helper()

	if sidebarCursor(t, r) >= 0 {
		return false
	}

	_, want := r.Cell(below)

	r.Press("j")
	moved := sidebarCursor(t, r)
	r.Press("k")

	return moved == want && sidebarCursor(t, r) < 0
}

// TestFocusOrder covers the panels tab moves through at each layout.
//
// The full layout's panels are the sidebar and the main panel and then the Up next panel where it
// shows. The compact and mini layouts have the main panel alone.
//
// The main panel has the focus first, and tab moves it to the next panel and around. The panels
// that tab moves through from there are the order turned to start after the main panel. Where the
// main panel is alone, tab changes nothing on the frame.
func TestFocusOrder(t *testing.T) {
	t.Parallel()

	// tests lists each window size with its panels, from the left.
	tests := []struct {
		want          []string
		width, height int
	}{
		{width: 120, height: 36, want: []string{focusSidebar, focusMain}},
		{width: 179, height: 40, want: []string{focusSidebar, focusMain}},
		{width: 200, height: 50, want: []string{focusSidebar, focusMain, focusUpNext}},
		{width: 80, height: 24, want: []string{focusMain}},
		{width: 60, height: 12, want: []string{focusMain}},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%dx%d", tt.width, tt.height), func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				r := focusRig(t, tt.width, tt.height)

				if len(tt.want) == 1 {
					before := r.Rows()
					r.Press("tab")
					assert.Equal(t, before, r.Rows(), "tab changes nothing")

					return
				}

				require.Equal(t, focusMain, focused(t, r.Rig, tt.width, tt.height))

				var reached []string

				for range tt.want {
					r.Press("tab")
					reached = append(reached, focused(t, r.Rig, tt.width, tt.height))
				}

				at := slices.Index(tt.want, focusMain)
				assert.Equal(t, append(slices.Clone(tt.want[at+1:]), tt.want[:at+1]...), reached)
			})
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
		keys          []string
		want          []string
		width, height int
	}{
		{
			width: 120, height: 36, keys: []string{"tab", "tab", "shift+tab", "shift+tab"},
			want: []string{focusSidebar, focusMain, focusSidebar, focusMain},
		},
		{
			width: 200, height: 50,
			keys: []string{"tab", "tab", "tab", "shift+tab"},
			want: []string{focusUpNext, focusSidebar, focusMain, focusSidebar},
		},
		{
			width: 80, height: 24, keys: []string{"tab", "shift+tab"},
			want: []string{focusMain, focusMain},
		},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%dx%d", tt.width, tt.height), func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				r := focusRig(t, tt.width, tt.height)
				before := r.Rows()

				for i, key := range tt.keys {
					r.Press(key)
					assert.Equal(t, tt.want[i], focused(t, r.Rig, tt.width, tt.height), "after key %d", i)

					if tt.want[i] == focusSidebar {
						assert.True(t, cursorOnMarked(t, r.Rig, "♪ Tracks"), "the cursor starts on the Albums row")
					}
				}

				if tt.width < layout.FullMinWidth {
					assert.Equal(t, before, r.Rows(), "tab changes nothing in the compact layout")
				}
			})
		})
	}
}

// TestSidebarFocusKeys covers the keys of the sidebar while it has focus. j and k move its cursor,
// and enter acts as a click on the row does:
//   - it opens the Queue view and the Settings view.
//   - it makes a source active.
//   - it opens the add source menu and takes the focus to the main panel.
//
// Other keys go on to the open view, and the sidebar keeps the focus.
func TestSidebarFocusKeys(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := focusRig(t, 120, 36)
		cursorOn := func(text string) bool {
			t.Helper()

			_, row := r.Cell(text)

			return sidebarCursor(t, r.Rig) == row
		}

		r.Press("tab", "j", "down", "j")
		assert.True(t, cursorOn("≡ Queue"), "past Playlists, which follows Tracks")

		r.Press("enter")
		assert.Equal(t, "Queue", crumb(r.Rig), "enter opens the Queue view")
		assert.Equal(t, focusSidebar, focused(t, r.Rig, 120, 36), "the sidebar keeps the focus")

		// The views, then Local and server 1, then the add source row, and Settings.
		r.Press("G")
		assert.True(t, cursorOn("⚙ Settings"))

		r.Press("enter")
		require.True(t, strings.HasPrefix(crumb(r.Rig), "Settings"), "enter on Settings opens the Settings view")

		r.Press("k", "k", "enter")
		assert.Contains(t, r.Frame(), "▎ ● server 1", "enter on a source makes it active")

		r.Press("j", "enter")
		assert.Equal(t, "Sources", crumb(r.Rig), "the add source row opens the Sources view")
		assert.True(t, addMenuShows(r.Rig))
		assert.Equal(t, focusMain, focused(t, r.Rig, 120, 36), "the menu takes the focus to the main panel")

		r.Press("esc", "tab")
		assert.True(t, cursorOnMarked(t, r.Rig, "● Local"), "the cursor starts on the SOURCES header of the open view")

		r.Ctrl.EXPECT().Toggle(mock.Anything).Return(nil).Once()
		r.Press("space")
		assert.Equal(t, focusSidebar, focused(t, r.Rig, 120, 36), "the playback keys go on with the sidebar in focus")
	})
}

// TestSidebarTargets covers the rows the sidebar's cursor stops on, each a row of the sidebar whose
// zone takes a click.
//
// The rows are every view, the sources, and the add source row, and Settings, less the sources that
// do not fit a short window.
//
// The cursor walks down from the first row until it stops. A stop on a marked row shows no row of
// its own in the selection colors, and the marked rows, the Albums row and the active source's, are
// never next to each other. A click on each other stop's row changes the frame.
func TestSidebarTargets(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		views := len(panelview.AllTabs())

		r := focusRig(t, 120, 36)
		r.Press("tab", "g")

		stops := []int{sidebarCursor(t, r.Rig)}

		for range 2 * views {
			r.Press("j")

			at := sidebarCursor(t, r.Rig)
			if at >= 0 && at == stops[len(stops)-1] {
				break
			}

			stops = append(stops, at)
		}

		require.Len(t, stops, views+2+2, "every view, the two sources, the add source row and Settings")

		for _, row := range stops {
			if row < 0 {
				continue
			}

			fresh := focusRig(t, 120, 36)
			before := fresh.Rows()

			fresh.ClickAlone(layout.Margin+1, row)
			assert.NotEqual(t, before, fresh.Rows(), "the zone of row %d takes a click", row)
		}
	})
}
