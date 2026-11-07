// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/widget/dialog"
)

// drawnSettingsBoard draws the Settings view of a settings section board into a canvas the
// size of the board's main panel.
func drawnSettingsBoard(t *testing.T, state *State) *canvas.Canvas {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(settingsPanelWidth, settingsPanelHeight, pal.Base)
	state.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: settingsPanelWidth, Height: settingsPanelHeight}, nil, pal)

	return cv
}

// TestSettingsSectionStyles covers the colors the plain-text section boards cannot show:
//   - The section's title is in bold.
//   - The cursor's row is on the selection colors, with its label in bold.
//   - The chosen pill is on the accent, and the others are on the alternate surface.
//   - The stepper's arrows are dimmer than its value.
//   - The buttons and a text setting's field are on the alternate surface.
//   - Read-only values are in text-muted, and hints are in text-dim.
//   - A list's columns keep their own colors away from the cursor.
func TestSettingsSectionStyles(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	pill, chosen := pal.Style(theme.TextMuted, theme.SurfaceAlt, false), pal.Style(theme.AccentFg, theme.Accent, true)
	button := pal.Style(theme.Text, theme.SurfaceAlt, false)
	field := button
	arrow := pal.Style(theme.TextMuted, theme.SurfaceAlt, false)
	bg := func(token theme.Token) canvas.Style { return pal.Style(token, theme.Background, false) }

	// tests lists texts of a board's panel rows and the style each is drawn in.
	tests := []struct {
		board, name, text string
		style             canvas.Style
		row               int
	}{
		{"settings-playback-120x36", "title", "Playback", pal.Title, 1},
		{"settings-playback-120x36", "rate picker", "Auto", field, 3},
		{"settings-playback-120x36", "rate picker arrow", "▾", arrow, 3},
		{"settings-playback-120x36", "hint", "Auto plays", pal.Dim, 4},
		{"settings-playback-120x36", "read-only value", "44.1 kHz ·", bg(theme.TextMuted), 6},
		{"settings-playback-120x36", "cursor label", "ReplayGain", pal.CursorBold, 11},
		{"settings-playback-120x36", "pill on the cursor row", "Off", pill, 11},
		{"settings-playback-120x36", "chosen mode", "Album", chosen, 11},
		{"settings-playback-120x36", "stepper arrow", style.GlyphStepDown, pill, 14},
		{"settings-playback-120x36", "stepper value", "0.0 dB", button, 14},
		{"settings-playback-120x36", "row label", "Preamp", pal.Text, 14},
		{"settings-library-120x36", "buttons", "Rescan now", button, 3},
		{"settings-library-120x36", "folder", "~/Music", pal.Text, 7},
		{"settings-library-120x36", "folder status", "watching", bg(theme.TextMuted), 7},
		{"settings-library-120x36", "cursor folder", "/mnt/nas", pal.CursorBold, 8},
		{"settings-library-120x36", "cursor folder status", "checking", pal.Cursor, 8},
		{"settings-library-120x36", "remove on the cursor row", "Remove", button, 8},
		{"settings-sources-120x36", "title button", "Open Sources view", button, 1},
		{"settings-sources-120x36", "kind", "files", bg(theme.TextDim), 7},
		{"settings-sources-120x36", "ready", "● ready", bg(theme.Success), 7},
		{"settings-sources-120x36", "not checked", "● not checked", bg(theme.TextDim), 8},
		{"settings-sources-120x36", "in search", "in search", pal.Text, 7},
		{"settings-sources-120x36", "cursor source", "Plex", pal.CursorBold, 10},
		{"settings-sources-120x36", "cursor status", "▲ not linked", pal.Cursor, 10},
		{"settings-sources-120x36", "rule", style.GlyphRule, pal.Border, 11},
		{"settings-scrobbling-120x36", "linked mark", style.GlyphDone, bg(theme.Success), 3},
		{"settings-scrobbling-120x36", "linked text", "linked as nick", bg(theme.TextMuted), 3},
		{"settings-scrobbling-120x36", "unlink", "Unlink", button, 3},
		{"settings-scrobbling-120x36", "cursor status", "not linked", pal.Cursor, 10},
		{"settings-scrobbling-120x36", "link", "Link…", button, 10},
		{"settings-desktop-120x36", "status mark", style.GlyphDone, bg(theme.Success), 23},
		{"settings-desktop-120x36", "status text", "session bus", bg(theme.TextMuted), 23},
		{"settings-desktop-120x36", "reopen on", "On", chosen, 15},
		{"settings-desktop-120x36", "chosen close with q", "Keep playing", chosen, 12},
		{"settings-desktop-120x36", "quit gofi pill", "Quit gofi", pill, 12},
		{"settings-desktop-120x36", "terminal picker", "System default", field, 18},
		{"settings-desktop-120x36", "terminal picker arrow", "▾", arrow, 18},
		{"settings-advanced-120x36", "chosen cover art", "Auto", chosen, 6},
		{"settings-advanced-120x36", "cover art pill", "Sixel", pill, 6},
		{"settings-advanced-120x36", "directory label", "Data", pal.Muted, 17},
		{"settings-advanced-120x36", "directory", "~/.local/share/gofi", pal.Text, 17},
		{"settings-advanced-120x36", "log level", "info", pal.Text, 22},
		{"settings-advanced-120x36", "secrets backend", "OS keyring", bg(theme.TextMuted), 9},
	}

	for _, tt := range tests {
		t.Run(tt.board+" "+tt.name, func(t *testing.T) {
			t.Parallel()

			rows := strings.Split(drawnSettingsBoard(t, settingsBoardState(t, tt.board)).Render(), "\n")
			require.Greater(t, len(rows), tt.row)

			assert.Equal(t, designtest.StyleCode(t, tt.style), designtest.StyleAt(t, rows[tt.row], tt.text))
		})
	}
}

// TestSettingsSectionZones covers the zones of a section's pane: each line the cursor stops on,
// each pill of a choice, each arrow of a stepper, each button, and each section of the list.
func TestSettingsSectionZones(t *testing.T) {
	t.Parallel()

	zones := drawnSettingsBoard(t, settingsBoardState(t, "settings-playback-120x36")).Zones()
	tags := make(map[any]bool, len(zones))

	for _, zone := range zones {
		tags[zone.Tag] = true
	}

	for _, tag := range []any{
		LineZone{Stop: 0},
		LineZone{Stop: 4},
		PickerZone{Stop: 0},
		PillZone{Stop: 1, Pill: 3},
		StepZone{Stop: 2, By: -1},
		StepZone{Stop: 4, By: 1},
		SectionZone{Section: SectionPlayback},
		SectionZone{Section: SectionAdvanced},
	} {
		assert.True(t, tags[tag], "%#v", tag)
	}

	library := drawnSettingsBoard(t, settingsBoardState(t, "settings-library-120x36")).Zones()
	buttons := 0

	for _, zone := range library {
		if _, ok := zone.Tag.(ButtonZone); ok {
			buttons++
		}
	}

	assert.Equal(t, 3, buttons, "Add folder…, Rescan now, and Remove on the cursor's row alone")
}

// TestDrawPaneScrolls covers a pane too short for its lines: it scrolls so the cursor's line
// and the line below it show, and draws nothing past its last row.
func TestDrawPaneScrolls(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	lines := make([]paneLine, 0, 12)

	for i := range 12 {
		lines = append(lines, paneLine{
			act: pressAct(nil), label: "row " + string(rune('a'+i)), cells: nil, value: noValue(), kind: paneRow,
		})
	}

	cv := canvas.New(20, 4, pal.Base)
	drawPane(cv, &layout.Rect{Col: 0, Row: 0, Width: 20, Height: 4}, lines, &paneLook{cursor: 9, button: 0}, pal)

	rows := strings.Split(cv.Plain(), "\n")
	assert.Equal(t, "row h", strings.TrimSpace(rows[0]))
	assert.Equal(t, "row j", strings.TrimSpace(rows[2]), "the cursor's line")
	assert.Equal(t, "row k", strings.TrimSpace(rows[3]), "and the line below it")

	cv = canvas.New(20, 4, pal.Base)
	drawPane(cv, &layout.Rect{Col: 0, Row: 0, Width: 20, Height: 4}, lines, &paneLook{cursor: 11, button: 0}, pal)
	assert.Equal(t, "row l", strings.TrimSpace(strings.Split(cv.Plain(), "\n")[3]), "the last line ends the pane")
}

// TestDrawPaneButtonsFocus covers the button in focus on the cursor's row of several buttons
// underlining its label, and a row of one button underlining nothing.
func TestDrawPaneButtonsFocus(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	plain := pal.Style(theme.Text, theme.SurfaceAlt, false)
	focused := plain
	focused.Underline = true

	cv := canvas.New(30, 1, pal.Base)
	drawPaneButtons(cv, 30, 0, []string{"One", "Two"}, &paneSpot{stop: 0, button: 1, cursor: true}, pal)

	row := cv.Render()
	assert.Equal(t, designtest.StyleCode(t, plain), designtest.StyleAt(t, row, "One"))
	assert.Equal(t, designtest.StyleCode(t, focused), designtest.StyleAt(t, row, "Two"))

	cv = canvas.New(30, 1, pal.Base)
	drawPaneButtons(cv, 30, 0, []string{"Only"}, &paneSpot{stop: 0, button: 0, cursor: true}, pal)
	assert.Equal(t, designtest.StyleCode(t, plain), designtest.StyleAt(t, cv.Render(), "Only"))
}

// TestDrawPaneValueNone covers values that draw nothing: no value, and a cursor-only button
// away from the cursor.
func TestDrawPaneValueNone(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	line := layout.Rect{Col: 0, Row: 0, Width: 20, Height: 1}

	for _, value := range []paneValue{noValue(), cursorButtonValue(dialog.RemoveCopy), {kind: valueKind(99)}} {
		cv := canvas.New(20, 1, pal.Base)
		assert.Equal(t, 20, drawPaneValue(cv, &line, &value, &paneSpot{stop: 0, button: 0, cursor: false}, pal))
		assert.Empty(t, strings.TrimSpace(cv.Plain()))
	}
}
