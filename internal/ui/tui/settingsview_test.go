// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// Where the Settings panel sits on the settings board.
const (
	// settingsBoard is the plain-text frame of the settings board.
	settingsBoard = "settings-appearance-120x36.txt"
	// settingsPanelWidth is the width of the main panel on the board.
	settingsPanelWidth = 96
	// settingsPanelHeight is the height of the main panel on the board.
	settingsPanelHeight = 29
)

// boardThemes returns the themes the settings board lists, in its order: nine of the built-in
// themes, with the Terminal theme third.
func boardThemes(t *testing.T) []*theme.Theme {
	t.Helper()

	builtin, err := theme.Builtin()
	require.NoError(t, err)

	byID := make(map[string]*theme.Theme, len(builtin))
	for _, each := range builtin {
		byID[each.ID] = each
	}

	ids := []string{
		"gofi-dark", "gofi-light", theme.TerminalID, "catppuccin-mocha", "catppuccin-latte", "tokyo-night",
		"gruvbox-dark", "nord", "dracula",
	}
	themes := make([]*theme.Theme, 0, len(ids))

	for _, id := range ids {
		require.Contains(t, byID, id)
		themes = append(themes, byID[id])
	}

	return themes
}

// settingsBoardPanel returns the main panel cut from the settings board, one line per row.
func settingsBoardPanel(t *testing.T) string {
	t.Helper()

	area := rect{col: sidebarWidth, row: fullTop, width: settingsPanelWidth, height: settingsPanelHeight}

	return strings.Join(frameRegion(t, settingsBoard, &area), "\n")
}

// drawBoardSettings draws the Settings view the board shows, with the cursor moved to Catppuccin
// Mocha, into a canvas the size of the board's main panel.
func drawBoardSettings(t *testing.T, rig *settingsRig) *canvas.Canvas {
	t.Helper()

	pal := gofiPalette(t)
	cv := canvas.New(settingsPanelWidth, settingsPanelHeight, pal.base)

	drawSettings(cv, &rect{col: 0, row: 0, width: settingsPanelWidth, height: settingsPanelHeight}, rig.state, pal)

	return cv
}

// boardCursorRig returns the board's Settings view with the cursor on Catppuccin Mocha.
func boardCursorRig(t *testing.T) *settingsRig {
	t.Helper()

	rig := newBoardRig(t)
	rig.state.resize(settingsPanelHeight)
	rig.pressAll("down", "down", "down")

	return rig
}

// TestSettingsMatchesBoard covers the panel reproducing the main panel of the settings board
// cell for cell.
func TestSettingsMatchesBoard(t *testing.T) {
	t.Parallel()

	got := drawBoardSettings(t, boardCursorRig(t)).Plain()

	assert.Equal(t, settingsBoardPanel(t), got)
}

// TestSettingsStyles covers the colors the plain-text board cannot show: the focused border,
// the buttons and the kept theme, the mark and the cursor row, and the appearance choice.
func TestSettingsStyles(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	rows := strings.Split(drawBoardSettings(t, boardCursorRig(t)).Render(), "\n")

	// tests lists texts on panel rows and the style each is drawn in.
	tests := []struct {
		name  string
		text  string
		style canvas.Style
		row   int
	}{
		{"focused title", "Settings", pal.accentBold, 0},
		{"section title", "Appearance", pal.title, 1},
		{"button", "Import…", pal.style(theme.Text, theme.SurfaceAlt, false), 3},
		{"kept theme", "gofi Dark ▾", pal.accentBold, 3},
		{"note", "every view", pal.dim, 4},
		{"selected section", "Appearance", pal.style(theme.Text, theme.SurfaceAlt, true), 4},
		{"mark of the kept theme", glyphInUse, pal.accent, 7},
		{"kept theme name", "gofi Dark", pal.title, 7},
		{"theme name", "gofi Light", pal.text, 8},
		{"theme appearance", "light", pal.dim, 8},
		{"cursor row name", "Catppuccin Mocha", pal.cursorBold, 10},
		{"cursor row appearance", "dark", pal.cursor, 10},
		{"hint", "Preview", pal.dim, 17},
		{"chosen appearance", "Auto", pal.style(theme.AccentFg, theme.Accent, true), 19},
		{"other appearance", "Light", pal.style(theme.TextMuted, theme.SurfaceAlt, false), 19},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, styleCode(t, tt.style), styleAt(t, rows[tt.row], tt.text))
		})
	}
}

// TestSettingsAppearanceFocus covers the appearance choice taking the selection colors while it
// has focus, and the cursor row of the theme list turning to the alternate surface.
func TestSettingsAppearanceFocus(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	rig := boardCursorRig(t)
	rig.state.focus = focusAppearance

	cv := drawBoardSettings(t, rig)
	rows := strings.Split(cv.Render(), "\n")

	assert.Equal(t, settingsBoardPanel(t), cv.Plain(), "focus changes no text")
	assert.Equal(t, styleCode(t, pal.cursorBold), styleAt(t, rows[19], "Appearance"))
	assert.Equal(t, styleCode(t, pal.style(theme.Text, theme.SurfaceAlt, true)), styleAt(t, rows[10], "Catppuccin"))
	assert.Equal(t, styleCode(t, pal.style(theme.TextDim, theme.SurfaceAlt, false)), styleAt(t, rows[10], "dark"))
}

// TestDrawSections covers the selected section filling the section list's width with the
// accent marker at its left edge: on the alternate surface while the section's controls have
// focus, and on the selection colors while the list has it. The others are muted, and each
// takes clicks.
func TestDrawSections(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)

	// tests lists whether the list has focus, and the fill, marker and name styles it selects
	// with.
	tests := []struct {
		name             string
		listFocus        bool
		fill, mark, bold canvas.Style
	}{
		{
			"controls in focus", false, pal.style(theme.Text, theme.SurfaceAlt, false),
			pal.style(theme.Accent, theme.SurfaceAlt, false), pal.style(theme.Text, theme.SurfaceAlt, true),
		},
		{"list in focus", true, pal.cursor, pal.style(theme.Accent, theme.SelectionBg, false), pal.cursorBold},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			state := newBoardRig(t).state
			state.listFocus = tt.listFocus

			got := canvas.New(20, 9, pal.base)
			drawSections(got, &rect{col: 0, row: 0, width: 20, height: 9}, state, pal)

			want := canvas.New(20, 9, pal.base)
			for i, name := range []string{"Playback", "Library", "", "Sources", "Scrobbling", "Notifications", "Advanced"} {
				want.Text(2, 1+i, name, pal.muted, -1)
			}

			want.Fill(0, 3, 18, 1, tt.fill)
			want.Text(0, 3, glyphSelected, tt.mark, -1)
			want.Text(2, 3, "Appearance", tt.bold, -1)

			assert.Equal(t, want.Render(), got.Render())
			assert.Len(t, got.Zones(), len(settingsSections()))
		})
	}
}

// TestSettingsListFocusLook covers what the pane shows while the section list has focus: the
// section under the list's cursor with no cursor of its own, and the Appearance section with
// its theme cursor on the alternate surface and its appearance choice unselected.
func TestSettingsListFocusLook(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)

	state := settingsBoardState(t, "settings-playback-120x36")
	state.listFocus = true
	rows := strings.Split(drawnSettingsBoard(t, state).Render(), "\n")
	assert.Equal(t, styleCode(t, pal.text), styleAt(t, rows[11], "ReplayGain"), "no row takes the cursor")

	rig := boardCursorRig(t)
	rig.state.listFocus = true
	rows = strings.Split(drawBoardSettings(t, rig).Render(), "\n")
	assert.Equal(t, styleCode(t, pal.style(theme.Text, theme.SurfaceAlt, true)), styleAt(t, rows[10], "Catppuccin"))
	assert.Equal(t, styleCode(t, pal.text), styleAt(t, rows[19], "Appearance"))
}

// TestSettingsShortPanel covers a panel too short for every theme, such as the compact
// layout's: the list shows the rows around the cursor, and the hint and the appearance choice
// stay below it.
func TestSettingsShortPanel(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	rig := newBoardRig(t)
	rig.state.resize(17)
	rig.pressAll("G")

	cv := canvas.New(80, 17, pal.base)
	drawSettings(cv, &rect{col: 0, row: 0, width: 80, height: 17}, rig.state, pal)

	lines := strings.Split(cv.Plain(), "\n")

	assert.Contains(t, lines[7], "Gruvbox Dark")
	assert.Contains(t, lines[9], "Dracula")
	assert.Contains(t, lines[10], "│ "+strings.Repeat("─", 57)+" │")
	assert.Contains(t, lines[11], "Preview applies instantly")
	assert.Contains(t, lines[13], "Auto   Dark   Light")
	assert.Contains(t, lines[14], "Auto follows your terminal background.")
	assert.Contains(t, lines[4], " for every view. Import Ghostty, base16/base24 or… ", "the note is cut short")
}

// TestSettingsNoThemes covers a view with no themes drawing its sections and appearance choice
// and an empty list.
func TestSettingsNoThemes(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	rig := newSettingsRig(t, nil, themePick{name: "gofi", mode: appearanceAuto})

	cv := canvas.New(settingsPanelWidth, settingsPanelHeight, pal.base)
	drawSettings(cv, &rect{col: 0, row: 0, width: settingsPanelWidth, height: settingsPanelHeight}, rig.state, pal)

	plain := cv.Plain()

	assert.Contains(t, plain, "Import…    Export…")
	assert.NotContains(t, plain, "▾")
	assert.Contains(t, plain, "Auto   Dark   Light")

	_, handled := rig.pressAll("j")
	assert.True(t, handled)
	assert.Equal(t, focusAppearance, rig.state.focus)

	rig.pressAll("right")
	assert.Equal(t, themePick{name: "gofi", mode: appearanceDark}, rig.state.pick)
	assert.Equal(t, []string{"gofi/dark"}, rig.applied)
}

// TestSettingsScroll covers the theme list keeping the cursor in view without blank rows below
// the last theme when the panel grows.
func TestSettingsScroll(t *testing.T) {
	t.Parallel()

	builtin, err := theme.Builtin()
	require.NoError(t, err)

	last := len(builtin) - 1
	rig := newSettingsRig(t, builtin, themePick{name: "one", mode: appearanceLight})
	rig.state.resize(17)
	require.Equal(t, last, rig.state.list.cursor, "One Light is the last theme")
	require.Equal(t, last-3+1, rig.state.list.offset)

	pal := gofiPalette(t)
	cv := canvas.New(settingsPanelWidth, settingsPanelHeight, pal.base)
	drawSettings(cv, &rect{col: 0, row: 0, width: settingsPanelWidth, height: settingsPanelHeight}, rig.state, pal)

	lines := strings.Split(cv.Plain(), "\n")

	assert.Contains(t, lines[7], builtin[last-themeListRows+1].Name, "the first of the last nine themes")
	assert.Contains(t, lines[7+themeListRows-1], "One Light")
	assert.Contains(t, lines[7+themeListRows], "───")
}
