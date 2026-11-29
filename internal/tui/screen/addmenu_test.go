// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package screen_test

import (
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// addMenuWidth is the width of the add source menu on the board: Navidrome / Subsonic, a space
// on either side and the borders.
const addMenuWidth = 24

// The add source menu's kinds, in its order, with the dialog each opens.
var addKinds = []kind.Kind{
	kind.Jellyfin(), kind.Subsonic(), kind.Plex(), kind.SoundCloud(),
	kind.YouTube(),
}

// addingRig returns a mouse rig at a window size with the sign-ins of every kind of source, on the
// Sources view.
//
// It is called inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//   - width: the window width.
//   - height: the window height.
//   - accts: the sign-ins, built outside the bubble.
//
// Returns:
//   - *mouseRig: the rig.
func addingRig(t *testing.T, width, height int, accts *accountstest.Accounts) *mouseRig {
	t.Helper()

	files := designAlbums()
	r := rigOver(t, width, height, files, files, signingIn(accts, nil))
	r.Press(panelview.TabSources.Key())

	return r
}

// TestAddMenuBoard covers the add source menu as the add menu board draws it, at the boards' sizes.
//
// n opens it on the row under the Sources panel's top border, with its right border under the add
// source button's last cell. Jellyfin, Navidrome / Subsonic, Plex, SoundCloud and YouTube sit two
// cells in. The first is in the selection colors and bold. Each entry is a zone of its own inside
// the box's.
//
// A click on each entry opens the dialog of its kind, before any of the dialog's calls run, and a
// click on the box's border keeps the menu open.
func TestAddMenuBoard(t *testing.T) {
	t.Parallel()

	// tests lists each window size with the column of the menu's left border.
	tests := []struct {
		width, height, col int
	}{
		{width: 120, height: 36, col: 93},
		{width: 200, height: 50, col: 133},
		{width: 80, height: 24, col: 53},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%dx%d", tt.width, tt.height), func(t *testing.T) {
			t.Parallel()

			accts := fullAccounts(t)

			synctest.Test(t, func(t *testing.T) {
				r := addingRig(t, tt.width, tt.height, accts)
				r.Press("n")
				require.True(t, addMenuShows(r.Rig))

				top := layout.MainPanel(tt.width, tt.height).Row
				button, _ := r.cellIn(t, " + "+caption.AddSourceLabel+" ", top, 0)
				rows := r.Lines()
				end := tt.col + addMenuWidth - 1

				assert.Equal(t, button+canvas.Width(" + "+caption.AddSourceLabel+" ")-1, end, "the menu ends under the button's last cell")
				assert.Equal(t, "╭"+strings.Repeat("─", addMenuWidth-style.BorderCells)+"╮", cells(rows[top+1], tt.col, addMenuWidth))
				assert.Equal(t, "╰"+strings.Repeat("─", addMenuWidth-style.BorderCells)+"╯", cells(rows[top+7], tt.col, addMenuWidth))

				for i, name := range []string{"Jellyfin", "Navidrome / Subsonic", "Plex", "SoundCloud", "YouTube"} {
					row := top + 2 + i
					assert.Equal(t, "│ "+name+strings.Repeat(" ", addMenuWidth-3-len(name))+"│",
						cells(rows[row], tt.col, addMenuWidth))
				}

				pal, styled := designtest.Palette(t), r.Rows()
				styleAt := func(col, row int) string { return designtest.CellStyle(t, styled[row], col) }

				assert.Equal(t, designtest.SGR(pal.Style(theme.SelectionFg, theme.SelectionBg, true)), styleAt(tt.col+2, top+2))
				assert.Equal(t, designtest.SGR(pal.Style(theme.Text, theme.Surface, false)), styleAt(tt.col+2, top+3))
				assert.Equal(t, designtest.SGR(pal.Style(theme.BorderFocus, theme.Surface, false)), styleAt(tt.col, top+1))

				r.ClickAlone(tt.col, top+1)
				assert.True(t, addMenuShows(r.Rig), "the box's border is a zone of its own")

				for i, kind := range addKinds {
					time.Sleep(rig.ClickApart)
					openFlow(t, r.Rig, tea.MouseClickMsg{X: tt.col + 2, Y: top + 2 + i, Button: tea.MouseLeft, Mod: 0}, kind.Title)
					assert.Nil(t, r.Update(tea.MouseReleaseMsg{X: tt.col + 2, Y: top + 2 + i, Button: tea.MouseLeft, Mod: 0}))

					r.Press("esc", "n")
					require.True(t, addMenuShows(r.Rig))
				}
			})
		})
	}
}

// TestAddMenuKeys covers the keys of the open add source menu:
//   - the movement keys move its cursor within the five kinds.
//   - enter opens the flow of the kind under it and closes the menu.
//   - esc and n close it.
//   - other keys wait for it.
//   - q quits.
func TestAddMenuKeys(t *testing.T) {
	t.Parallel()

	accts := fullAccounts(t)

	synctest.Test(t, func(t *testing.T) {
		r := addingRig(t, 120, 36, accts)

		r.Press("n")
		require.True(t, addMenuShows(r.Rig))
		assert.Equal(t, 0, menuCursor(t, r), "the menu opens on Jellyfin")

		for _, step := range []struct {
			key  string
			want int
		}{
			{key: "j", want: 1},
			{key: "down", want: 2},
			{key: "j", want: 3},
			{key: "j", want: 4},
			{key: "j", want: 4},
			{key: "k", want: 3},
			{key: "up", want: 2},
			{key: "k", want: 1},
			{key: "k", want: 0},
			{key: "x", want: 0},
		} {
			r.Press(step.key)
			assert.Equal(t, step.want, menuCursor(t, r), "after %q", step.key)
			assert.True(t, addMenuShows(r.Rig), "the menu stays open after %q", step.key)
		}

		assert.Empty(t, r.admin.Removed, "x waits for the menu rather than asking to remove a source")
		assert.NotContains(t, r.Frame(), "Remove server 1")

		r.Press("esc")
		assert.False(t, addMenuShows(r.Rig), "esc closes the menu")

		r.Press("n", "n")
		assert.False(t, addMenuShows(r.Rig), "n closes the menu it opened")

		r.Press("n")

		cmd := r.Update(r.Key("q"))
		require.NotNil(t, cmd)
		assert.Equal(t, tea.QuitMsg{}, cmd(), "q quits from the menu")
	})

	// kinds lists each entry with the dialog it opens.
	kinds := []struct {
		want kind.Kind
		name string
	}{
		{name: "Jellyfin", want: kind.Jellyfin()},
		{name: "Navidrome / Subsonic", want: kind.Subsonic()},
		{name: "Plex", want: kind.Plex()},
		{name: "SoundCloud", want: kind.SoundCloud()},
		{name: "YouTube", want: kind.YouTube()},
	}

	for i, kind := range kinds {
		t.Run(kind.name, func(t *testing.T) {
			t.Parallel()

			accts := fullAccounts(t)

			synctest.Test(t, func(t *testing.T) {
				r := addingRig(t, 120, 36, accts)
				r.Press("n")

				for range i {
					r.Press("j")
				}

				// The flow opens as the view's ask lands, before any of its calls run.
				openFlow(t, r.Rig, r.Key("enter"), kind.want.Title)
				assert.False(t, addMenuShows(r.Rig), "the menu closes as the flow opens")
			})
		})
	}
}

// TestAddMenuOpens covers what opens the add source menu and what a click does while it shows:
//   - the sidebar's add source row opens the Sources view with the menu over it, from another view
//     and from the Search view.
//   - the panel's button opens it.
//   - a click on an entry opens its flow.
//   - a click outside it closes it and goes no further.
//   - the mini layout opens no menu.
func TestAddMenuOpens(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newMouseRig(t, 120, 36)

		r.Press("/")
		require.Equal(t, "Search", crumb(r.Rig))

		r.clickText(t, "+ "+caption.AddSourceLabel, fullTop)
		assert.Equal(t, titleOf(panelview.TabSources), crumb(r.Rig), "the sidebar's row opens the Sources view")
		assert.False(t, searchTyping(t, r.Rig), "the search closes")
		assert.True(t, addMenuShows(r.Rig))

		// cardTitles returns the styles of the cards' titles, which show the card under the cursor.
		cardTitles := func() []string {
			titles := make([]string, 0, 2)

			for _, name := range []string{"Local", "server 1"} {
				_, row := r.Cell("─ " + name + " ─")
				titles = append(titles, designtest.StyleAt(t, r.Rows()[row], name))
			}

			return titles
		}

		focused := cardTitles()
		require.NotEqual(t, focused[0], focused[1], "the card under the cursor shows apart")
		r.clickText(t, "Credentials", fullTop)
		assert.False(t, addMenuShows(r.Rig), "a click outside closes the menu")
		assert.Equal(t, focused, cardTitles(), "the click goes no further")

		r.clickText(t, " + "+caption.AddSourceLabel+" ", 0)
		require.True(t, addMenuShows(r.Rig), "the panel's button opens the menu")

		r.clickText(t, "Navidrome / Subsonic", fullTop)
		assert.Contains(t, r.Frame(), "╭─ Add Navidrome / Subsonic ─", "a click on an entry opens its flow")
		assert.False(t, addMenuShows(r.Rig))

		mini := newMouseRig(t, 120, 36)
		col, row := mini.cellOf(t, "+ "+caption.AddSourceLabel, fullTop)

		mini.Size(60, 12)
		mini.ClickAlone(col, row)
		mini.Size(120, 36)
		assert.False(t, addMenuShows(mini.Rig), "the mini layout has no Sources view to open it over")
		assert.Equal(t, titleOf(panelview.TabAlbums), crumb(mini.Rig))
	})
}

// openFlow hands the TUI msg, then delivers the asks its commands make, such as the secrets gate's,
// until the dialog with title shows.
//
// The dialog's own calls are left unrun, so a sign-in that needs nothing from the user does not
// finish and close the dialog. It fails the test when the commands run out first.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - msg: the message that starts the flow, such as a key press.
//   - title: the title of the dialog the flow opens.
func openFlow(t *testing.T, r *rig.Rig, msg tea.Msg, title string) {
	t.Helper()

	pending := []tea.Cmd{r.Update(msg)}

	for !strings.Contains(r.Frame(), title) {
		require.NotEmpty(t, pending, "the dialog %q opens", title)

		next := pending[0]
		pending = pending[1:]

		if next == nil {
			continue
		}

		switch delivered := next().(type) {
		case tea.BatchMsg:
			pending = append(pending, delivered...)
		default:
			pending = append(pending, r.Update(delivered))
		}
	}
}

// menuCursor returns the place of the add source menu's highlighted kind, as the frame of a
// 120x36 rig draws it in the selection colors.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//
// Returns:
//   - int: the place, from 0.
func menuCursor(t *testing.T, r *mouseRig) int {
	t.Helper()

	const menuCol = 93

	top := layout.MainPanel(120, 36).Row
	rows := r.Rows()
	selected := designtest.SGR(designtest.Palette(t).Style(theme.SelectionFg, theme.SelectionBg, true))

	for i := range addKinds {
		if designtest.CellStyle(t, rows[top+2+i], menuCol+2) == selected {
			return i
		}
	}

	require.Fail(t, "no kind is highlighted")

	return -1
}

// cells returns width cells of a row from a column, for rows whose cells each hold one rune.
//
// Parameters:
//   - row: the row, as plain text.
//   - col: the first cell.
//   - width: how many cells.
//
// Returns:
//   - string: the cells.
func cells(row string, col, width int) string {
	runes := []rune(row)

	return string(runes[col : col+width])
}
