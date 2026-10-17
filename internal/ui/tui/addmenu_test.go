// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	jellyfindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/jellyfin"
	keyringdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/keyring"
	plexdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/plex"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	soundclouddialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/soundcloud"
	subsonicdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/subsonic"
	youtubedialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/youtube"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// addMenuWidth is the width of the add source menu on the board: Navidrome / Subsonic, a space
// on either side and the borders.
const addMenuWidth = 24

// addingRig returns a mouse rig at a window size with fake adders for every kind of source, on
// the Sources view.
func addingRig(t *testing.T, width, height int) *mouseRig {
	t.Helper()

	rig := newMouseRig(t, width, height)
	rig.m.opts.Adder, rig.m.opts.Jellyfin, rig.m.opts.Plex = designtest.NewSubsonic(), designtest.NewJellyfin(t), designtest.NewPlex(t)
	rig.m.opts.YouTube, rig.m.opts.SoundCloud = newFakeYouTube(t), designtest.NewSoundCloud(t, boardSoundCloudSource())

	pressAndLoad(t, rig.m, tabPress(tabSources))

	return rig
}

// TestAddMenuBoard covers the add source menu as the add menu board draws it, at the boards'
// sizes: n opens it on the row under the Sources panel's top border with its right border under
// the add source button's last cell, Jellyfin, Navidrome / Subsonic, Plex, SoundCloud and YouTube
// two cells in, the first in the selection colors and bold, and each entry a zone of its own
// inside the box's.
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
			require.True(t, rig.m.view.adding.open)

			top := mainPanelRect(tt.width, tt.height).Row
			button, _ := rig.cellIn(t, " + "+signin.AddSourceCopy+" ", top, 0)
			rows := rig.rows()
			end := tt.col + addMenuWidth - 1

			assert.Equal(t, button+canvas.Width(" + "+signin.AddSourceCopy+" ")-1, end, "the menu ends under the button's last cell")
			assert.Equal(t, "╭"+strings.Repeat("─", addMenuWidth-style.BorderCells)+"╮", cells(rows[top+1], tt.col, addMenuWidth))
			assert.Equal(t, "╰"+strings.Repeat("─", addMenuWidth-style.BorderCells)+"╯", cells(rows[top+7], tt.col, addMenuWidth))

			for i, name := range []string{"Jellyfin", "Navidrome / Subsonic", "Plex", "SoundCloud", "YouTube"} {
				row := top + 2 + i
				assert.Equal(t, "│ "+name+strings.Repeat(" ", addMenuWidth-3-len(name))+"│",
					cells(rows[row], tt.col, addMenuWidth))
				assert.Equal(t, menuItemZone{index: i}, rig.tagAt(tt.col+2, row))
			}

			assert.Equal(t, menuBoxZone{}, rig.tagAt(tt.col, top+1))

			pal := &rig.m.palette
			cv := rig.m.frame()
			assert.Equal(t, pal.Style(theme.SelectionFg, theme.SelectionBg, true), cv.StyleAt(tt.col+2, top+2))
			assert.Equal(t, pal.Style(theme.Text, theme.Surface, false), cv.StyleAt(tt.col+2, top+3))
			assert.Equal(t, pal.Style(theme.BorderFocus, theme.Surface, false), cv.StyleAt(tt.col, top+1))
		})
	}
}

// TestAddMenuKeys covers the keys of the open add source menu: the movement keys move its cursor
// within the five kinds, enter opens the flow of the kind under it and closes the menu, esc and
// n close it, other keys wait for it, and q quits.
func TestAddMenuKeys(t *testing.T) {
	t.Parallel()

	rig := addingRig(t, 120, 36)
	menu := &rig.m.view.adding

	pressAndLoad(t, rig.m, keyRune('n'))
	require.True(t, menu.open)
	assert.Equal(t, 0, menu.cursor, "the menu opens on Jellyfin")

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
		assert.Equal(t, step.want, menu.cursor, "after %q", step.key.String())
		assert.True(t, menu.open, "the menu stays open after %q", step.key.String())
	}

	assert.Empty(t, rig.admin.removed, "x waits for the menu rather than asking to remove a source")
	assert.Empty(t, rig.m.view.sources.removing)

	pressAndLoad(t, rig.m, keyCode(tea.KeyEscape))
	assert.False(t, menu.open, "esc closes the menu")

	pressAndLoad(t, rig.m, keyRune('n'))
	pressAndLoad(t, rig.m, keyRune('n'))
	assert.False(t, menu.open, "n closes the menu it opened")

	pressAndLoad(t, rig.m, keyRune('n'))

	cmd := send(rig.m, keyRune('q'))
	require.NotNil(t, cmd)
	assert.Equal(t, tea.QuitMsg{}, cmd(), "q quits from the menu")

	// kinds lists each entry with the dialog it opens.
	kinds := []struct {
		want dialog.Dialog
		name string
	}{
		{name: "Jellyfin", want: &jellyfindialog.Dialog{}},
		{name: "Navidrome / Subsonic", want: &subsonicdialog.Dialog{}},
		{name: "Plex", want: &plexdialog.Dialog{}},
		{name: "SoundCloud", want: &soundclouddialog.Dialog[Source]{}},
		{name: "YouTube", want: &youtubedialog.Dialog[Source]{}},
	}

	for i, kind := range kinds {
		t.Run(kind.name, func(t *testing.T) {
			t.Parallel()

			rig := addingRig(t, 120, 36)
			pressAndLoad(t, rig.m, keyRune('n'))

			for range i {
				pressAndLoad(t, rig.m, keyRune('j'))
			}

			// The flow opens as the key lands, before any of its calls run.
			send(rig.m, keyCode(tea.KeyEnter))
			assert.IsType(t, kind.want, rig.m.view.dialog)
			assert.False(t, rig.m.view.adding.open, "the menu closes as the flow opens")
		})
	}
}

// TestAddMenuOpens covers what opens the add source menu and what a click does while it shows:
// the sidebar's add source row opens the Sources view with the menu over it from another view and
// from the Search view, the panel's button opens it, a click on an entry opens its flow, a click
// outside it closes it and goes no further, and the mini layout opens no menu.
func TestAddMenuOpens(t *testing.T) {
	t.Parallel()

	rig := newMouseRig(t, 120, 36)
	rig.m.opts.Adder = designtest.NewSubsonic()

	pressAndLoad(t, rig.m, keyRune('/'))
	require.True(t, rig.m.view.searching)

	rig.clickText(t, "+ "+signin.AddSourceCopy, fullTop)
	assert.Equal(t, tabSources, rig.m.view.tab, "the sidebar's row opens the Sources view")
	assert.False(t, rig.m.view.searching, "the search closes")
	assert.True(t, rig.m.view.adding.open)

	focused := rig.m.view.sources.cursor
	rig.clickText(t, "Credentials", fullTop)
	assert.False(t, rig.m.view.adding.open, "a click outside closes the menu")
	assert.Equal(t, focused, rig.m.view.sources.cursor, "the click goes no further")

	rig.clickText(t, " + "+signin.AddSourceCopy+" ", 0)
	require.True(t, rig.m.view.adding.open, "the panel's button opens the menu")

	rig.clickText(t, subsonicKindCopy, fullTop)
	assert.IsType(t, &subsonicdialog.Dialog{}, rig.m.view.dialog, "a click on an entry opens its flow")
	assert.False(t, rig.m.view.adding.open)

	mini := newMouseRig(t, 60, 12)
	drain(t, mini.m, mini.m.openAddMenu())
	assert.False(t, mini.m.view.adding.open, "the mini layout has no Sources view to open it over")
}

// TestAddMenuSecretsGate covers an entry of the add source menu opening its flow through the
// secrets store's check, which opens the No keyring available dialog for the flow while no
// keyring answers.
func TestAddMenuSecretsGate(t *testing.T) {
	t.Parallel()

	rig := gateRig(t, fmt.Errorf("open secrets: %w", secrets.ErrUnavailable))
	rig.send(t, tabPress(tabSources))
	rig.send(t, keyRune('n'))
	rig.send(t, keyCode(tea.KeyEnter))

	dialog, ok := rig.model.view.dialog.(*keyringdialog.Dialog[serverFlow])
	require.True(t, ok, "the check opens the keyring dialog in the flow's place")
	assert.Equal(t, serverFlow{key: "", kind: flowJellyfin}, dialog.Flow())
}

// TestAddMenuYouTubeSkipsGate covers YouTube in the add source menu while no keyring answers: its
// dialog opens at once, without the secrets store's check, since no account and the browser
// cookies keep no credentials, and it checks yt-dlp as it opens.
func TestAddMenuYouTubeSkipsGate(t *testing.T) {
	t.Parallel()

	rig := gateRig(t, fmt.Errorf("open secrets: %w", secrets.ErrUnavailable))
	adder := newFakeYouTube(t)
	rig.model.opts.YouTube = adder

	rig.send(t, tabPress(tabSources))
	rig.send(t, keyRune('n'))

	for range 4 {
		rig.send(t, keyRune('j'))
	}

	rig.send(t, keyCode(tea.KeyEnter))

	dialog, ok := rig.model.view.dialog.(*youtubedialog.Dialog[Source])
	require.True(t, ok, "the dialog opens in place of the keyring dialog")
	assert.Equal(t, youtube.ModeNone, dialog.Mode())
	assert.Equal(t, "probe", adder.Called())
	assert.Contains(t, drawnDialog(t, dialog), "yt-dlp 2026.08.19 · deno 2.9.7", "the check of yt-dlp landed")
}

// TestDrawAddMenuNarrow covers the add source menu in a panel too narrow for it: the menu stays
// inside the panel's border with its names cut short, and a closed menu draws nothing.
func TestDrawAddMenuNarrow(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	panel := layout.Rect{Col: 0, Row: 0, Width: 20, Height: 8}
	cv := canvas.New(panel.Width, panel.Height, pal.Base)

	drawAddMenu(cv, &panel, &addMenu{cursor: 1, open: false}, pal)
	assert.Equal(t, strings.Repeat(" ", panel.Width), strings.Split(cv.Plain(), "\n")[1], "a closed menu draws nothing")

	drawAddMenu(cv, &panel, &addMenu{cursor: 1, open: true}, pal)

	rows := strings.Split(cv.Plain(), "\n")
	assert.Equal(t, " ╭────────────────╮ ", rows[1])
	assert.Equal(t, " │ Navidrome / S… │ ", rows[3])
	assert.Equal(t, pal.Style(theme.SelectionFg, theme.SelectionBg, true), cv.StyleAt(3, 3))
}

// cells returns width cells of a row from a column, for rows whose cells each hold one rune.
func cells(row string, col, width int) string {
	runes := []rune(row)

	return string(runes[col : col+width])
}
