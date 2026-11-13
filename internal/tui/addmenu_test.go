// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"strings"
	"testing"

	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	accountdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account"
	keyringdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/keyring"
	sourcesview "github.com/nicholas-fedor/gofi/internal/tui/panel/sources"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// addMenuWidth is the width of the add source menu on the board: Navidrome / Subsonic, a space
// on either side and the borders.
const addMenuWidth = 24

// addingRig returns a mouse rig at a window size with fake adders for every kind of source, on
// the Sources view.
func addingRig(t *testing.T, width, height int) *mouseRig {
	t.Helper()

	rig := newMouseRig(t, width, height)
	accts := accounts.NewAccounts(t)
	accts.SoundCloud = accounts.NewSoundCloud(t, new(boardSoundCloudSource()))
	useYouTube(&rig.m.opts, accts, newFakeYouTube(t))

	pressAndLoad(t, rig.m, tabPress(panelview.TabSources))

	return rig
}

// TestAddMenuBoard covers the add source menu as the add menu board draws it, at the boards' sizes.
// n opens it on the row under the Sources panel's top border, with its right border under the add
// source button's last cell. Jellyfin, Navidrome / Subsonic, Plex, SoundCloud and YouTube sit two
// cells in. The first is in the selection colors and bold. Each entry is a zone of its own inside
// the box's.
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

			rig := addingRig(t, tt.width, tt.height)
			pressAndLoad(t, rig.m, keyRune('n'))
			require.True(t, rig.m.view.sources.MenuOpen())

			top := layout.MainPanel(tt.width, tt.height).Row
			button, _ := rig.cellIn(t, " + "+caption.AddSourceLabel+" ", top, 0)
			rows := rig.rows()
			end := tt.col + addMenuWidth - 1

			assert.Equal(t, button+canvas.Width(" + "+caption.AddSourceLabel+" ")-1, end, "the menu ends under the button's last cell")
			assert.Equal(t, "╭"+strings.Repeat("─", addMenuWidth-style.BorderCells)+"╮", cells(rows[top+1], tt.col, addMenuWidth))
			assert.Equal(t, "╰"+strings.Repeat("─", addMenuWidth-style.BorderCells)+"╯", cells(rows[top+7], tt.col, addMenuWidth))

			for i, name := range []string{"Jellyfin", "Navidrome / Subsonic", "Plex", "SoundCloud", "YouTube"} {
				row := top + 2 + i
				assert.Equal(t, "│ "+name+strings.Repeat(" ", addMenuWidth-3-len(name))+"│",
					cells(rows[row], tt.col, addMenuWidth))
				assert.Equal(t, sourcesview.KindZone{Index: i}, rig.tagAt(tt.col+2, row))
			}

			assert.Equal(t, menu.BoxZone{}, rig.tagAt(tt.col, top+1))

			pal := &rig.m.palette
			cv := rig.m.frame()
			assert.Equal(t, pal.Style(theme.SelectionFg, theme.SelectionBg, true), cv.StyleAt(tt.col+2, top+2))
			assert.Equal(t, pal.Style(theme.Text, theme.Surface, false), cv.StyleAt(tt.col+2, top+3))
			assert.Equal(t, pal.Style(theme.BorderFocus, theme.Surface, false), cv.StyleAt(tt.col, top+1))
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

	rig := addingRig(t, 120, 36)
	menu := rig.m.view.sources

	pressAndLoad(t, rig.m, keyRune('n'))
	require.True(t, menu.MenuOpen())
	assert.Equal(t, 0, menuCursor(t, rig), "the menu opens on Jellyfin")

	for _, step := range []struct {
		key  tea.KeyPressMsg
		want int
	}{
		{key: keyRune('j'), want: 1},
		{key: keyCode(tea.KeyDown), want: 2},
		{key: keyRune('j'), want: 3},
		{key: keyRune('j'), want: 4},
		{key: keyRune('j'), want: 4},
		{key: keyRune('k'), want: 3},
		{key: keyCode(tea.KeyUp), want: 2},
		{key: keyRune('k'), want: 1},
		{key: keyRune('k'), want: 0},
		{key: keyRune('x'), want: 0},
	} {
		pressAndLoad(t, rig.m, step.key)
		assert.Equal(t, step.want, menuCursor(t, rig), "after %q", step.key.String())
		assert.True(t, menu.MenuOpen(), "the menu stays open after %q", step.key.String())
	}

	assert.Empty(t, rig.admin.Removed, "x waits for the menu rather than asking to remove a source")
	assert.False(t, rig.m.view.sources.Removing())

	pressAndLoad(t, rig.m, keyCode(tea.KeyEscape))
	assert.False(t, menu.MenuOpen(), "esc closes the menu")

	pressAndLoad(t, rig.m, keyRune('n'))
	pressAndLoad(t, rig.m, keyRune('n'))
	assert.False(t, menu.MenuOpen(), "n closes the menu it opened")

	pressAndLoad(t, rig.m, keyRune('n'))

	cmd := send(rig.m, keyRune('q'))
	require.NotNil(t, cmd)
	assert.Equal(t, tea.QuitMsg{}, cmd(), "q quits from the menu")

	// kinds lists each entry with the dialog it opens.
	kinds := []struct {
		want dialog.Dialog
		name string
	}{
		{name: "Jellyfin", want: &accountdialog.Dialog{}},
		{name: "Navidrome / Subsonic", want: &accountdialog.Dialog{}},
		{name: "Plex", want: &accountdialog.Dialog{}},
		{name: "SoundCloud", want: &accountdialog.Dialog{}},
		{name: "YouTube", want: &accountdialog.Dialog{}},
	}

	for i, kind := range kinds {
		t.Run(kind.name, func(t *testing.T) {
			t.Parallel()

			rig := addingRig(t, 120, 36)
			pressAndLoad(t, rig.m, keyRune('n'))

			for range i {
				pressAndLoad(t, rig.m, keyRune('j'))
			}

			// The flow opens as the view's ask lands, before any of its calls run.
			openFlow(t, rig.m, press(t, rig.m, keyCode(tea.KeyEnter)))
			assert.IsType(t, kind.want, rig.m.view.dialog)
			assert.False(t, rig.m.view.sources.MenuOpen(), "the menu closes as the flow opens")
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

	rig := newMouseRig(t, 120, 36)
	rig.m.opts.SignIn = accounts.NewAccounts(t)

	pressAndLoad(t, rig.m, keyRune('/'))
	require.True(t, rig.m.view.search.Showing())

	rig.clickText(t, "+ "+caption.AddSourceLabel, fullTop)
	assert.Equal(t, panelview.TabSources, rig.m.view.tab, "the sidebar's row opens the Sources view")
	assert.False(t, rig.m.view.search.Showing(), "the search closes")
	assert.True(t, rig.m.view.sources.MenuOpen())

	focused := rig.m.view.sources.Cursor()
	rig.clickText(t, "Credentials", fullTop)
	assert.False(t, rig.m.view.sources.MenuOpen(), "a click outside closes the menu")
	assert.Equal(t, focused, rig.m.view.sources.Cursor(), "the click goes no further")

	rig.clickText(t, " + "+caption.AddSourceLabel+" ", 0)
	require.True(t, rig.m.view.sources.MenuOpen(), "the panel's button opens the menu")

	rig.clickText(t, "Navidrome / Subsonic", fullTop)
	assert.IsType(t, &accountdialog.Dialog{}, rig.m.view.dialog, "a click on an entry opens its flow")
	assert.False(t, rig.m.view.sources.MenuOpen())

	mini := newMouseRig(t, 60, 12)
	drain(t, mini.m, mini.m.openAddMenu())
	assert.False(t, mini.m.view.sources.MenuOpen(), "the mini layout has no Sources view to open it over")
}

// TestAddMenuSecretsGate covers an entry of the add source menu opening its flow through the
// secrets store's check, which opens the No keyring available dialog for the flow while no
// keyring answers.
func TestAddMenuSecretsGate(t *testing.T) {
	t.Parallel()

	rig := gateRig(t, fmt.Errorf("open secrets: %w", secrets.ErrUnavailable))
	rig.send(t, tabPress(panelview.TabSources))
	rig.send(t, keyRune('n'))
	rig.send(t, keyCode(tea.KeyEnter))

	dialog, ok := rig.model.view.dialog.(*keyringdialog.Dialog[tea.Msg])
	require.True(t, ok, "the check opens the keyring dialog in the flow's place")
	assert.Contains(t, opened(t, dialog.Flow()), accountdialog.Jellyfin().Title)
}

// TestAddMenuYouTubeSkipsGate covers YouTube in the add source menu while no keyring answers. Its
// dialog opens at once, without the secrets store's check, since no account and the browser cookies
// keep no credentials. It checks yt-dlp as it opens.
func TestAddMenuYouTubeSkipsGate(t *testing.T) {
	t.Parallel()

	rig := gateRig(t, fmt.Errorf("open secrets: %w", secrets.ErrUnavailable))
	adder := newFakeYouTube(t)
	useYouTube(&rig.model.opts, rig.accts, adder)

	rig.send(t, tabPress(panelview.TabSources))
	rig.send(t, keyRune('n'))

	for range 4 {
		rig.send(t, keyRune('j'))
	}

	rig.send(t, keyCode(tea.KeyEnter))

	dialog, ok := rig.model.view.dialog.(*accountdialog.Dialog)
	require.True(t, ok, "the dialog opens in place of the keyring dialog")
	assert.Equal(t, youtubelogin.ModeNone, youTubeMode(t, dialog))
	assert.Equal(t, "probe", adder.Called())
	assert.Contains(t, drawnDialog(t, dialog), "yt-dlp 2026.08.19 · deno 2.9.7", "the check of yt-dlp landed")
}

// menuCursor returns the place of the add source menu's highlighted kind, as the frame of a
// 120x36 rig draws it in the selection colors.
func menuCursor(t *testing.T, rig *mouseRig) int {
	t.Helper()

	const menuCol = 93

	top := layout.MainPanel(120, 36).Row
	cv := rig.m.frame()
	selected := rig.m.palette.Style(theme.SelectionFg, theme.SelectionBg, true)

	for i := range len([]string{"Jellyfin", "Navidrome / Subsonic", "Plex", "SoundCloud", "YouTube"}) {
		if cv.StyleAt(menuCol+2, top+2+i) == selected {
			return i
		}
	}

	require.Fail(t, "no kind is highlighted")

	return -1
}

// cells returns width cells of a row from a column, for rows whose cells each hold one rune.
func cells(row string, col, width int) string {
	runes := []rune(row)

	return string(runes[col : col+width])
}

// TestAddYouTubeFlow covers adding YouTube from the Sources view. The add source menu's YouTube
// entry opens the dialog, which checks yt-dlp. Add source adds the source with no account, and the
// dialog closes. The source joins the sources and is tested at once.
func TestAddYouTubeFlow(t *testing.T) {
	t.Parallel()

	rig, adder := youtubeRig(t)
	tested := &accounts.TestedServer{Err: nil, Tests: 0}
	adder.Source.Searcher, adder.Source.Test = tested, tested.Test

	rig.send(t, tabPress(panelview.TabSources))
	rig.send(t, keyRune('n'))

	for range 4 {
		rig.send(t, keyRune('j'))
	}

	rig.send(t, keyCode(tea.KeyEnter))

	add, ok := rig.model.view.dialog.(*accountdialog.Dialog)
	require.True(t, ok)
	assert.Contains(t, drawnDialog(t, add), "✓ yt-dlp", "the check landed")

	rig.send(t, tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	rig.send(t, keyCode(tea.KeyEnter))

	assert.Nil(t, rig.model.view.dialog, "the add closed the dialog")

	src, ok := rig.model.follower.ByKey(boardYouTubeKey)
	require.True(t, ok, "the source joined the sources")
	assert.Equal(t, "YouTube", src.Name)
	assert.Equal(t, source.StatusConnected, src.Status, "the test answered")
	assert.Equal(t, 1, tested.Tests)
	assert.Equal(t, "probe\nanonymous", adder.Called())
}
