// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/settings/appearance"
)

// rescanButton is Rescan now's place among the buttons of the Library section's Music folders
// row.
const rescanButton = 1

// zoneRig returns the Settings view of a settings section board over a parsing store, with the
// section list in focus.
//
// Parameters:
//   - t: the test.
//   - board: the board's name.
//
// Returns:
//   - *sectionRig: the rig.
func zoneRig(t *testing.T, board string) *sectionRig {
	t.Helper()

	rig := newSectionRig(t, board)
	rig.state.listFocus = true

	return rig
}

// click clicks a zone of the view and requires the view to take it.
//
// Parameters:
//   - t: the test.
//   - tag: the zone's tag.
//
// Returns:
//   - []tea.Msg: the messages the click led to, in order.
func (r *sectionRig) click(t *testing.T, tag any) []tea.Msg {
	t.Helper()

	cmd, ok := r.state.Click(tag)
	require.True(t, ok, "%T", tag)

	return r.land(t, cmd)
}

// TestSettingsZoneClicks covers clicks on the Settings view.
//
// A click on a section opens it, and one on a line moves the cursor to it with the focus on the
// section's controls. A click on a pill chooses it, one on an arrow steps its stepper, and one on a
// button presses it.
func TestSettingsZoneClicks(t *testing.T) {
	t.Parallel()

	rig := zoneRig(t, "settings-playback-120x36")

	assert.Empty(t, rig.click(t, pane.LineZone{Stop: 3}))
	assert.False(t, rig.state.listFocus)
	assert.Equal(t, 3, rig.state.stop())

	rig.click(t, pane.PillZone{Stop: 1, Pill: 3})
	assert.Equal(t, "auto", rig.state.values.Text(settings.ReplayGainKey))
	assert.Equal(t, 1, rig.state.stop())

	for name, tag := range map[string]any{
		"the chosen pill writes nothing": pane.PillZone{Stop: 1, Pill: 3},
		"no such pill":                   pane.PillZone{Stop: 1, Pill: 9},
		"a stepper has no pill":          pane.PillZone{Stop: 2, Pill: 0},
		"a choice has no arrow":          pane.StepZone{Stop: 1, By: 1},
		"no such line":                   pane.ButtonZone{Stop: 9, Button: 0},
	} {
		cmd, ok := rig.state.Click(tag)
		assert.True(t, ok, name)
		assert.Nil(t, cmd, name)
	}

	rig.click(t, pane.StepZone{Stop: 2, By: 1})
	assert.InDelta(t, 0.5, rig.state.values.Number(settings.ReplayGainPreampKey), 1e-9)

	rig.click(t, pane.PickerZone{Stop: 0})
	rig.click(t, pane.PickerItemZone{Index: 2})
	assert.Equal(t, "48000", rig.state.values.Text(settings.SampleRateKey), "the sample rate's menu chooses a rate")

	rig.state.listFocus = true
	rig.click(t, sectionZone{at: sectionLibrary})
	assert.Equal(t, sectionLibrary, rig.state.section)
	assert.False(t, rig.state.listFocus)

	msgs := rig.click(t, pane.ButtonZone{Stop: 0, Button: rescanButton})
	assert.Equal(t, []tea.Msg{pane.ActionMsg{Act: pane.ActionRescan}}, msgs)
	assert.Equal(t, rescanButton, rig.state.button)

	cmd, ok := rig.state.Click(struct{}{})
	assert.False(t, ok, "a zone that is not the view's")
	assert.Nil(t, cmd)
}

// TestSettingsZoneScroll covers the wheel over a section's lines moving the cursor. Over the
// Appearance section the wheel does nothing here, since its theme list takes it.
func TestSettingsZoneScroll(t *testing.T) {
	t.Parallel()

	rig := zoneRig(t, "settings-playback-120x36")

	cmd, ok := rig.state.Scroll(pane.LineZone{Stop: 0}, keymap.Down)
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, 2, rig.state.stop())
	assert.False(t, rig.state.listFocus)

	rig.state.section = sectionAppearance
	cmd, ok = rig.state.Scroll(pane.LineZone{Stop: 0}, keymap.Down)
	assert.True(t, ok)
	assert.Nil(t, cmd)

	_, ok = rig.state.Scroll(pane.PillZone{Stop: 0, Pill: 0}, keymap.Down)
	assert.False(t, ok, "a pill takes no wheel")

	_, ok = rig.state.DoubleClick(pane.LineZone{Stop: 0})
	assert.False(t, ok, "a line takes no double-click")
}

// TestThemeContext covers a right click on a theme row moving the focus to the theme list and the
// cursor to the theme, and giving the theme's menu, while a section's row has no menu.
func TestThemeContext(t *testing.T) {
	t.Parallel()

	rig := newBoardRig(t)
	rig.state.Resize(layout.Rect{Col: 0, Row: 0, Width: settingsPanelWidth, Height: settingsPanelHeight})

	rig.state.listFocus = true
	own, cmd, ok := rig.state.Context(appearance.ThemeRowZone{Index: 6})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.False(t, rig.state.listFocus)
	assert.Equal(t, "Catppuccin Latte light", current(t, rig.state))
	assert.Equal(t, "Catppuccin Latte", own.Title)
	assert.Len(t, own.Entries, 4)

	_, _, ok = rig.state.Context(sectionZone{at: 1})
	assert.False(t, ok)
}

// TestAppearanceZones covers the Appearance section's zones through the Settings view.
//
// A click on a theme or an appearance choice, a step of the wheel over a theme, and a double-click
// on one each move the focus from the section list to the section's controls, and reach the
// section. A click on a button the section asks with leaves the focus where it is.
func TestAppearanceZones(t *testing.T) {
	t.Parallel()

	rig := newBoardRig(t)
	rig.state.Resize(layout.Rect{Col: 0, Row: 0, Width: settingsPanelWidth, Height: settingsPanelHeight})

	rig.state.listFocus = true
	cmd, ok := rig.state.Click(appearance.ThemeRowZone{Index: 6})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.False(t, rig.state.listFocus)
	assert.Equal(t, "Catppuccin Latte light", current(t, rig.state))
	assert.NotEmpty(t, rig.applied, "the click previews the theme")

	rig.state.listFocus = true
	_, ok = rig.state.Scroll(appearance.ThemeRowZone{Index: 6}, keymap.Up)
	require.True(t, ok)
	assert.False(t, rig.state.listFocus)
	assert.Equal(t, "Catppuccin Frappé dark", current(t, rig.state), "the wheel moves the cursor")

	rig.state.listFocus = true
	cmd, ok = rig.state.DoubleClick(appearance.ThemeRowZone{Index: 6})
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.False(t, rig.state.listFocus)
	assert.Equal(t, keptMsg{pick: rig.kept[len(rig.kept)-1]}, cmd(), "the double-click keeps the theme")
	assert.Equal(t, "● Catppuccin Latte light", current(t, rig.state))

	rig.state.listFocus = true
	cmd, ok = rig.state.Click(appearance.ChoiceZone{Mode: theme.ModeLight})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.False(t, rig.state.listFocus)

	cmd, ok = rig.state.Click(appearance.ChoiceZone{Mode: theme.ModeAuto})
	require.True(t, ok)
	assert.NotNil(t, cmd, "auto asks the terminal for its background")

	rig.state.listFocus = true
	_, ok = rig.state.Click(importZone(t, rig.state))
	require.True(t, ok)
	assert.True(t, rig.state.listFocus, "a button leaves the focus on the section list")
}

// current returns the theme row under the cursor of the Appearance section's theme list.
//
// Its text runs together with one space between words, such as Catppuccin Latte light.
//
// Parameters:
//   - t: the test.
//   - state: the view, showing the Appearance section.
//
// Returns:
//   - string: the row's text.
func current(t *testing.T, state *State) string {
	t.Helper()

	row, ok := cursorTheme(t, state)
	require.True(t, ok, "a theme is under the cursor")

	return row
}

// cursorTheme returns the theme row the drawn panel paints on the cursor's fill, in the selection
// colors while the theme list has focus, or the alternate surface while the appearance choice has
// it.
//
// Parameters:
//   - t: the test.
//   - state: the view, showing the Appearance section.
//
// Returns:
//   - string: the row's text, with one space between words.
//   - bool: whether a theme row is under the cursor.
func cursorTheme(t *testing.T, state *State) (string, bool) {
	t.Helper()

	pal := designtest.Palette(t)
	cv := drawBoardSettings(t, &settingsRig{state: state, kept: nil, applied: nil})
	rendered, plain := strings.Split(cv.Render(), "\n"), strings.Split(cv.Plain(), "\n")
	fills := []string{designtest.SGR(pal.Cursor), designtest.SGR(pal.Style(theme.Text, theme.SurfaceAlt, false))}

	var rows []string

	for _, zone := range cv.Zones() {
		if _, ok := zone.Tag.(appearance.ThemeRowZone); !ok {
			continue
		}

		if !slices.Contains(fills, designtest.CellStyle(t, rendered[zone.Cells.Row], zone.Cells.Col+zone.Cells.Width-1)) {
			continue
		}

		var text strings.Builder

		for col := zone.Cells.Col; col < zone.Cells.Col+zone.Cells.Width; col++ {
			text.WriteString(designtest.CellText(t, plain[zone.Cells.Row], col))
		}

		rows = append(rows, strings.Join(strings.Fields(text.String()), " "))
	}

	require.LessOrEqual(t, len(rows), 1, "one theme row is under the cursor")

	if len(rows) == 0 {
		return "", false
	}

	return rows[0], true
}

// importZone returns the tag of the Appearance section's Import… button.
//
// It fails the test when the button is in no zone, or when the zone is not the button's.
//
// Parameters:
//   - t: the test.
//   - state: the view, showing the Appearance section.
//
// Returns:
//   - any: the zone's tag.
func importZone(t *testing.T, state *State) any {
	t.Helper()

	cv := drawBoardSettings(t, &settingsRig{state: state, kept: nil, applied: nil})

	tag, marked := designtest.ZoneAt(t, cv, "Import…")
	require.True(t, marked, "Import… is in a zone")
	require.Equal(t, "appearance.importThemeZone", fmt.Sprintf("%T", tag), "the zone under Import…")

	return tag
}

// TestThemeCursorZone covers the zone the menu key opens a menu at in Settings, which is the
// Appearance section's theme row under the cursor.
func TestThemeCursorZone(t *testing.T) {
	t.Parallel()

	rig := newBoardRig(t)
	rig.state.Resize(layout.Rect{Col: 0, Row: 0, Width: settingsPanelWidth, Height: settingsPanelHeight})

	_, _, ok := rig.state.Context(appearance.ThemeRowZone{Index: 6})
	require.True(t, ok)
	assert.Equal(t, appearance.ThemeRowZone{Index: 6}, rig.state.CursorZone())
}
