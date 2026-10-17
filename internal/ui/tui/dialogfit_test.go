// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/plex"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// TestDialogArea covers where the dialogs show: over every row above the six rows of the full
// layout's Now playing panel, and inside the compact layout's main panel, below the header and
// the tab strip and within the panel's border.
func TestDialogArea(t *testing.T) {
	t.Parallel()

	assert.Equal(t, layout.Rect{Col: 0, Row: 0, Width: 120, Height: 30}, dialogArea(120, 36))
	assert.Equal(t, layout.Rect{Col: 1, Row: 3, Width: 78, Height: 15}, dialogArea(80, 24))
	assert.Equal(t, layout.Rect{Col: 1, Row: 3, Width: 198, Height: 18}, dialogArea(200, 27), "a compact layout's panel")
}

// TestKeptRows covers the rows a dialog keeps in a short area: every row while it fits, then all
// but its gaps in their order, never its borders and each gap once, and then all but its lowest
// rows above the bottom border.
func TestKeptRows(t *testing.T) {
	t.Parallel()

	// tests lists each dialog height, room and gaps with the rows kept.
	tests := []struct {
		// name names the case.
		name string
		// gaps are the dialog's gaps.
		gaps []int
		// want are the rows kept.
		want []int
		// height and room are the dialog's height and the rows that fit.
		height, room int
	}{
		{name: "fits", height: 5, room: 6, gaps: []int{2}, want: []int{0, 1, 2, 3, 4}},
		{name: "gaps in order", height: 10, room: 8, gaps: []int{5, 1, 3}, want: []int{0, 2, 3, 4, 6, 7, 8, 9}},
		{
			name: "borders and repeats", height: 10, room: 8, gaps: []int{0, 9, 5, 5, 4},
			want: []int{0, 1, 2, 3, 6, 7, 8, 9},
		},
		{name: "cut above the bottom", height: 10, room: 6, gaps: []int{5}, want: []int{0, 1, 2, 3, 4, 9}},
		{name: "one row", height: 10, room: 1, gaps: nil, want: []int{0}},
		{name: "no room", height: 10, room: 0, gaps: nil, want: []int{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, keptRows(tt.height, tt.room, tt.gaps))
		})
	}
}

// gapDialogs returns the dialogs that name their gaps, each in the states that draw different
// rows: the fields and buttons in focus, a warning under the address, details read, both modes
// of Add Jellyfin and both phases of Link Plex.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - map[string]dialogDrawer: the dialogs by state.
func gapDialogs(t *testing.T) map[string]dialogDrawer {
	t.Helper()

	twoFolders := welcomeBoard(t)
	twoFolders.folders = append(twoFolders.folders, newTextField("/srv/music"))

	onSkip := welcomeBoard(t)
	onSkip.focus.at = slices.Index(onSkip.controls(), welcomeSkip)

	plain := subsonicBoard(t)
	plain.url, plain.focus.at = newTextField("http://music.example.org"), subsonicUserControl

	onURL := subsonicBoard(t)
	onURL.focus.at = subsonicURLControl

	password := jellyfinBoard(t)
	password.withPassword = true

	onContinue := keyringBoard()
	onContinue.focus.at = keyringContinueControl

	choosing := plexBoard(t)
	choosing.phase = plexChoosing
	choosing.choices = []plex.Resource{{Name: "Den"}, {Name: "Attic"}}

	many := plexBoard(t)
	many.phase = plexChoosing
	many.choices = []plex.Resource{{Name: "1"}, {Name: "2"}, {Name: "3"}, {Name: "4"}, {Name: "5"}, {Name: "6"}}

	return map[string]dialogDrawer{
		"welcome": welcomeBoard(t), "welcome with two folders": twoFolders, "welcome on skip": onSkip,
		"subsonic": subsonicBoard(t), "subsonic with a warning": plain, "subsonic on the address": onURL,
		"station":       newStationDialog(newFakeSetup(), testRun(t)),
		"quick connect": jellyfinBoard(t), "jellyfin password": password,
		"keyring": keyringBoard(), "keyring on continue": onContinue,
		"theme read": themeImportBoard(t), "theme unread": newThemeImportDialog(&fakeThemeKeeper{}, testRun(t), nil),
		"plex code": plexBoard(t), "plex servers": choosing, "plex many servers": many,
	}
}

// TestDialogGapsAreBlank covers every row a dialog names among its gaps holding nothing inside
// its border, in each of its states, so leaving the row out of a short area loses nothing.
func TestDialogGapsAreBlank(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)

	for name, dialog := range gapDialogs(t) {
		off := canvas.New(120, offscreenRows, pal.Base)
		dialog.draw(off, &layout.Rect{Col: 0, Row: 0, Width: 120, Height: offscreenRows}, pal)

		box, ok := dialogBox(off)
		require.True(t, ok, name)

		lister, listed := dialog.(gapLister)
		require.True(t, listed, name)

		rows := strings.Split(off.Plain(), "\n")

		for _, gap := range lister.gaps() {
			require.Positive(t, gap, name)
			require.Less(t, gap, box.Height-1, name)

			inside := string([]rune(rows[box.Row+gap])[box.Col+1 : box.Col+box.Width-1])
			assert.Equal(t, strings.Repeat(" ", box.Width-style.BorderCells), inside, "%s row %d", name, gap)
		}
	}
}

// TestDialogsKeepToTheCompactPanel covers every dialog, the remove dialog of the Sources view
// and the help overlay at 80x24: each shows inside the main panel, so the header, the tab strip
// and the panel's corners stay as they are, with its own border whole and its buttons, or the
// help's footer, still showing.
func TestDialogsKeepToTheCompactPanel(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	st := designState()

	// buttons names a text each dialog shows on its last rows.
	buttons := map[string]string{
		"welcome": startCopy, "welcome with two folders": startCopy, "welcome on skip": startCopy,
		"subsonic": "Add source", "subsonic with a warning": "Add source", "subsonic on the address": "Add source",
		"station": addStationCopy, "quick connect": usePasswordCopy, "jellyfin password": quickConnectCopy,
		"keyring": continueCopy, "keyring on continue": continueCopy,
		"theme read": importApplyCopy, "theme unread": importApplyCopy,
		"plex code": copyLinkCopy, "plex servers": addSourceCopy, "plex many servers": addSourceCopy,
		"help": "esc close", "remove": " " + removeCopy + " ",
	}

	dialogs := gapDialogs(t)

	for name, want := range buttons {
		vw := designView(t, "compact-albums")

		switch dialog := dialogs[name].(type) {
		case *welcomeState:
			vw.welcome = dialog
		case flowDialog:
			vw.dialog = dialog
		default:
			if name == "remove" {
				vw.tab, vw.sources = tabSources, boardSources(t)
				vw.sources.removing = boardServerKey

				break
			}

			vw.help.open = true
		}

		rows := strings.Split(render(80, 24, &st, &vw, pal).Plain(), "\n")

		assert.False(t, strings.ContainsAny(rows[0]+rows[1], "╭╮╰╯│"), "%s: the header and the tab strip", name)
		assert.True(t, strings.HasPrefix(rows[2], "╭─ "), "%s: %s", name, rows[2])
		assert.True(t, strings.HasSuffix(rows[2], "╮"), "%s: %s", name, rows[2])
		assert.True(t, strings.HasPrefix(rows[18], "╰─"), "%s: %s", name, rows[18])
		assert.True(t, strings.HasSuffix(rows[18], "─╯"), "%s: %s", name, rows[18])

		inside := strings.Join(rows[3:18], "\n")
		assert.Contains(t, inside, want, name)
		assert.Equal(t, strings.Count(inside, "╭"), strings.Count(inside, "╰"), "%s: the box is whole", name)
	}
}

// TestFittedDialogTakesClicks covers the clicks on a dialog fitted to the compact panel: its
// controls take clicks where they show once rows are left out, inside the panel, and Skip closes
// the first run.
func TestFittedDialogTakesClicks(t *testing.T) {
	t.Parallel()

	rig := mouseFlowRig(t, true)
	rig.send(t, tea.WindowSizeMsg{Width: 80, Height: 24})
	rig.model.keepZones()

	w := rig.model.view.welcome
	require.NotNil(t, w)

	inside := dialogArea(80, 24)

	for _, control := range []welcomeControl{welcomeDark, welcomeSkip, welcomeStart} {
		_, row := rig.cellOfZone(t, w.zoneOf(control))
		assert.True(t, row >= inside.Row && row < inside.Row+inside.Height, "%v at row %d", control, row)
	}

	rig.clickZone(t, w.zoneOf(welcomeDark))
	assert.Equal(t, appearanceDark, w.pick.mode)

	rig.model.keepZones()
	rig.clickZone(t, w.zoneOf(welcomeSkip))
	assert.Nil(t, rig.model.view.welcome, "Skip closed the first run")
}
