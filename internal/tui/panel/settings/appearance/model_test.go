// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package appearance

import (
	"errors"
	"slices"
	"testing"

	settingstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// settingsRig is an Appearance section wired to fakes.
type settingsRig struct {
	// state is the section.
	state *State
	// kept records each pick the section kept, in order.
	kept []theme.Pick
	// applied records each pick the section painted with, as name/mode.
	applied []string
}

// keptMsg is what the rig's keep of a pick delivers.
type keptMsg struct {
	// pick is the pick kept.
	pick theme.Pick
}

// The main panel on the settings boards.
const (
	// panelWidth is the width of the main panel on the board.
	panelWidth = 96
	// panelHeight is the height of the main panel on the board.
	panelHeight = 29
)

// errFake is a failure the tests give the fakes.
var errFake = errors.New("fake failure")

// newSettingsRig returns the Appearance section of themes with kept as the kept pick, on a dark
// terminal.
//
// The section keeps picks in the rig and runs its calls at once under the test's context.
//
// Parameters:
//   - t: the test.
//   - themes: the themes to list.
//   - kept: the kept pick.
//
// Returns:
//   - *settingsRig: the rig.
func newSettingsRig(t *testing.T, themes []*theme.Theme, kept theme.Pick) *settingsRig {
	t.Helper()

	rig := &settingsRig{state: nil, kept: nil, applied: nil}
	rig.state = New(&view.Runtime{Ctx: t.Context(), Run: designtest.Run(t)}, &Deps{
		Exporter: nil, KeepPick: func(pick theme.Pick) tea.Cmd {
			rig.kept = append(rig.kept, pick)

			return func() tea.Msg { return keptMsg{pick: pick} }
		},
		Apply: func(name, mode string) { rig.applied = append(rig.applied, name+"/"+mode) },
		Kept:  kept, Themes: themes, Detected: theme.Dark,
	})

	return rig
}

// newBoardRig returns the Appearance section the board shows, with the board's themes and gofi kept
// on auto.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *settingsRig: the rig.
func newBoardRig(t *testing.T) *settingsRig {
	t.Helper()

	return newSettingsRig(t, settingstest.Themes(t), theme.Pick{Name: "gofi", Mode: theme.ModeAuto})
}

// boardCursorRig returns the board's Appearance section, fitted to the board's panel, with the
// cursor on Catppuccin Mocha.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *settingsRig: the rig.
func boardCursorRig(t *testing.T) *settingsRig {
	t.Helper()

	rig := newBoardRig(t)
	rig.state.Resize(layout.Rect{Col: 0, Row: 0, Width: panelWidth, Height: panelHeight})
	rig.pressAll("down", "down", "down")

	return rig
}

// pressAll sends key presses to the section and returns the last result.
//
// Parameters:
//   - keys: the keys' names.
//
// Returns:
//   - tea.Cmd: the last key's command.
//   - bool: whether the section took the last key.
func (r *settingsRig) pressAll(keys ...string) (tea.Cmd, bool) {
	var (
		cmd     tea.Cmd
		handled bool
	)

	for _, key := range keys {
		cmd, handled = r.state.Key(key)
	}

	return cmd, handled
}

// TestNewSettingsState covers the cursor opening on the theme the kept pick paints with, among
// every built-in theme.
//
// The pick names it by family and appearance or by theme ID. A family with no light theme, such as
// Nord, opens on its dark theme under Light. A pick with an unknown name opens on the gofi family.
func TestNewSettingsState(t *testing.T) {
	t.Parallel()

	builtin := settingstest.BuiltinThemes(t)
	nord := slices.IndexFunc(builtin, func(th *theme.Theme) bool { return th.ID == "nord" })
	require.GreaterOrEqual(t, nord, 0)

	// tests lists kept picks and the row the cursor opens on.
	tests := []struct {
		name     string
		kept     theme.Pick
		detected theme.Appearance
		cursor   int
	}{
		{"family on a dark terminal", theme.Pick{Name: "gofi", Mode: theme.ModeAuto}, theme.Dark, 0},
		{"family on a light terminal", theme.Pick{Name: "gofi", Mode: theme.ModeAuto}, theme.Light, 1},
		{"family forced light", theme.Pick{Name: "catppuccin", Mode: theme.ModeLight}, theme.Dark, 6},
		{"single theme", theme.Pick{Name: "tokyo-night-storm", Mode: theme.ModeLight}, theme.Dark, 8},
		{"dark-only family under light", theme.Pick{Name: "nord", Mode: theme.ModeLight}, theme.Dark, nord},
		{"unknown theme", theme.Pick{Name: "missing", Mode: theme.ModeDark}, theme.Dark, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rig := newSettingsRig(t, builtin, tt.kept)
			rig.state.Detect(tt.detected)

			assert.Equal(t, tt.cursor, rig.state.list.Cursor)
			assert.Equal(t, focusThemes, rig.state.focus)
			assert.Empty(t, rig.applied, "opening paints nothing")
		})
	}
}

// TestSettingsResize covers the theme list fitting the panel, at most nine rows of it. The list
// pages by the rows that show and scrolls to keep the cursor in view.
func TestSettingsResize(t *testing.T) {
	t.Parallel()

	builtin, err := theme.Builtin()
	require.NoError(t, err)

	last := len(builtin) - 1
	rig := newSettingsRig(t, builtin, theme.Pick{Name: "gofi", Mode: theme.ModeDark})
	rig.state.Resize(layout.Rect{Col: 0, Row: 0, Width: panelWidth, Height: panelHeight})
	require.Equal(t, themeListRows, rig.state.rows, "the list shows at most nine rows, though more fit")
	require.Less(t, last, 3*themeListRows, "three pages reach the last theme")

	rig.pressAll("pgdown", "pgdown", "pgdown")
	assert.Equal(t, last, rig.state.list.Cursor, "three pages from the top end on the last theme")
	assert.Equal(t, last-themeListRows+1, rig.state.list.Offset)

	rig.state.Resize(layout.Rect{Col: 0, Row: 0, Width: panelWidth, Height: 17})
	assert.Equal(t, 3, rig.state.rows)
	assert.Equal(t, last-3+1, rig.state.list.Offset)

	assert.Equal(t, 1, themeRows(5, 24), "at least one row shows")
}

// TestSettingsAdd covers a newly imported theme joining the list with the cursor on it. The theme
// paints the screen and is kept. The pick names it and keeps the appearance chosen.
func TestSettingsAdd(t *testing.T) {
	t.Parallel()

	rig := newBoardRig(t)
	kept := settingstest.UserTheme(t)

	cmd := rig.state.Add(kept)
	require.NotNil(t, cmd)
	assert.Equal(t, keptMsg{pick: theme.Pick{Name: "dusk", Mode: theme.ModeAuto}}, cmd())

	assert.Equal(t, "dusk/"+theme.ModeAuto, rig.applied[len(rig.applied)-1])
	assert.Equal(t, kept, rig.state.choices[rig.state.list.Cursor].theme)
	assert.Equal(t, rig.state.pick, rig.state.kept)
}

// TestSettingsOffer covers themes read elsewhere joining the end of the list, with the pick and the
// cursor left where they were.
func TestSettingsOffer(t *testing.T) {
	t.Parallel()

	rig := newBoardRig(t)
	rows := len(rig.state.choices)
	pick, cursor := rig.state.pick, rig.state.list.Cursor

	rig.state.Offer([]*theme.Theme{settingstest.UserTheme(t)})

	require.Len(t, rig.state.choices, rows+1)
	assert.Equal(t, "dusk", rig.state.choices[rows].theme.ID)
	assert.Equal(t, pick, rig.state.pick)
	assert.Equal(t, cursor, rig.state.list.Cursor)
	assert.Empty(t, rig.applied, "nothing paints")
}

// TestSettingsPut covers a theme the theme editor saved. A new theme joins the end of the list as
// an import does, and a changed theme takes the place of the theme of its ID. Each is painted and
// kept with the cursor on it.
func TestSettingsPut(t *testing.T) {
	t.Parallel()

	rig := newBoardRig(t)
	rows := len(rig.state.choices)
	saved := settingstest.UserTheme(t)

	assert.NotNil(t, rig.state.Put(saved))
	require.Len(t, rig.state.choices, rows+1)

	changed := settingstest.UserTheme(t)
	changed.Name = "Dusk 2"
	rig.pressAll("g")

	assert.Nil(t, rig.state.Put(changed), "the pick is kept already")
	require.Len(t, rig.state.choices, rows+1, "the theme of its ID gives way")
	assert.Same(t, changed, rig.state.choices[rows].theme)
	assert.Equal(t, rows, rig.state.list.Cursor, "the cursor goes back to it")
	assert.Equal(t, theme.Pick{Name: "dusk", Mode: theme.ModeAuto}, rig.state.kept)
	assert.Equal(t, "dusk/"+theme.ModeAuto, rig.applied[len(rig.applied)-1])
	assert.Equal(t, []theme.Pick{{Name: "dusk", Mode: theme.ModeAuto}}, rig.kept)
}

// TestSettingsStored covers the pick the settings have after a change elsewhere becoming the one
// the view puts back as it closes, and a terminal that turns light moving the cursor to the
// theme the pick then paints with.
func TestSettingsStored(t *testing.T) {
	t.Parallel()

	rig := newBoardRig(t)

	rig.state.Stored(theme.Pick{Name: "tokyo-night-storm", Mode: theme.ModeDark})
	require.True(t, rig.state.Revert())
	assert.Equal(t, []string{"tokyo-night-storm/" + theme.ModeDark}, rig.applied)
	assert.Equal(t, "tokyo-night-storm", rig.state.choices[rig.state.list.Cursor].theme.ID)

	rig.state.Stored(theme.Pick{Name: "gofi", Mode: theme.ModeAuto})
	rig.state.Revert()
	rig.state.Detect(theme.Light)
	assert.Equal(t, "gofi-light", rig.state.choices[rig.state.list.Cursor].theme.ID)
}
