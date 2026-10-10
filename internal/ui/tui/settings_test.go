// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"cmp"
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
)

// fakeSettingSetter records the settings the Settings view writes, and fails each write with err.
type fakeSettingSetter struct {
	// err is what every write returns.
	err error
	// writes are the writes made, as key=value.
	writes []string
}

// Set records the write.
func (f *fakeSettingSetter) Set(_ context.Context, key string, args []string) (settings.Value, error) {
	f.writes = append(f.writes, key+"="+strings.Join(args, ","))

	return settings.Value{}, f.err
}

// settingsRig is a Settings view wired to fakes.
type settingsRig struct {
	// state is the view.
	state *settingsState
	// store records the writes.
	store *fakeSettingSetter
	// applied records each pick the view painted with, as name/mode.
	applied []string
}

// newSettingsRig returns the Settings view of themes with kept as the kept pick, on a dark
// terminal, with writes that run at once under the test's context.
func newSettingsRig(t *testing.T, themes []*theme.Theme, kept themePick) *settingsRig {
	t.Helper()

	rig := &settingsRig{state: nil, store: &fakeSettingSetter{err: nil, writes: nil}, applied: nil}
	rig.state = newSettingsState(&settingsDeps{
		store:    rig.store,
		apply:    func(name, mode string) { rig.applied = append(rig.applied, name+"/"+mode) },
		run:      testRun(t),
		kept:     kept,
		themes:   themes,
		detected: theme.Dark,
	})

	return rig
}

// newBoardRig returns the Settings view the board shows: the board's themes, with gofi kept on
// auto.
func newBoardRig(t *testing.T) *settingsRig {
	t.Helper()

	return newSettingsRig(t, boardThemes(t), themePick{name: "gofi", mode: appearanceAuto})
}

// pressAll sends key presses, as [tea.KeyPressMsg.String] names them, to the view and returns
// the last result.
func (r *settingsRig) pressAll(keys ...string) (tea.Cmd, bool) {
	var (
		cmd     tea.Cmd
		handled bool
	)

	for _, key := range keys {
		cmd, handled = r.state.key(key)
	}

	return cmd, handled
}

// TestNewSettingsState covers the cursor opening on the theme the kept pick paints with, by
// family and appearance, by theme ID, and on the gofi family for a name no theme has.
func TestNewSettingsState(t *testing.T) {
	t.Parallel()

	// tests lists kept picks and the row the cursor opens on.
	tests := []struct {
		name     string
		kept     themePick
		detected theme.Appearance
		cursor   int
	}{
		{"family on a dark terminal", themePick{name: "gofi", mode: appearanceAuto}, theme.Dark, 0},
		{"family on a light terminal", themePick{name: "gofi", mode: appearanceAuto}, theme.Light, 1},
		{"family forced light", themePick{name: "catppuccin", mode: appearanceLight}, theme.Dark, 4},
		{"single theme", themePick{name: "nord", mode: appearanceLight}, theme.Dark, 7},
		{"unknown theme", themePick{name: "missing", mode: appearanceDark}, theme.Dark, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rig := newSettingsRig(t, boardThemes(t), tt.kept)
			rig.state.detect(tt.detected)

			assert.Equal(t, tt.cursor, rig.state.list.cursor)
			assert.Equal(t, focusThemes, rig.state.focus)
			assert.Empty(t, rig.applied, "opening paints nothing")
		})
	}
}

// TestSettingsThemeKeys covers the movement keys previewing the theme under the cursor at once,
// naming a family when the family paints with that theme, and leaving other keys to the parent.
func TestSettingsThemeKeys(t *testing.T) {
	t.Parallel()

	// tests lists key presses, the cursor after them and the previews they paint.
	tests := []struct {
		name    string
		keys    []string
		cursor  int
		applied []string
		handled bool
	}{
		{"down to a light variant", []string{"j"}, 1, []string{"gofi/light"}, true},
		{
			"down to a dark family",
			[]string{"down", "down", "down"},
			3,
			[]string{"gofi/light", theme.TerminalID + "/auto", "catppuccin/auto"},
			true,
		},
		{"end", []string{"G"}, 8, []string{"dracula/auto"}, true},
		{"up at the top", []string{"up"}, 0, nil, true},
		{"page down", []string{"pgdown"}, 8, []string{"dracula/auto"}, true},
		{"seek key", []string{"left"}, 0, nil, false},
		{"play key", []string{"space"}, 0, nil, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rig := newBoardRig(t)
			cmd, handled := rig.pressAll(tt.keys...)

			assert.Nil(t, cmd)
			assert.Equal(t, tt.handled, handled)
			assert.Equal(t, tt.cursor, rig.state.list.cursor)
			assert.Equal(t, tt.applied, rig.applied)
			assert.Empty(t, rig.store.writes, "moving writes nothing")
		})
	}
}

// TestSettingsAppearanceKeys covers down past the last theme focusing the appearance choice,
// left and right previewing the family variant for each appearance, auto asking the terminal
// for its background, and up going back to the list.
func TestSettingsAppearanceKeys(t *testing.T) {
	t.Parallel()

	rig := newBoardRig(t)
	rig.pressAll("down", "down", "down", "G")
	rig.applied = nil

	rig.pressAll("down")
	require.Equal(t, focusAppearance, rig.state.focus)

	_, handled := rig.pressAll("G")
	assert.False(t, handled, "the choice has no use for list keys")

	rig.pressAll("k", "j")
	assert.Equal(t, focusAppearance, rig.state.focus, "up leaves the choice and down comes back")
	assert.Equal(t, 8, rig.state.list.cursor)
	assert.Empty(t, rig.applied, "moving between the controls paints nothing")

	rig.pressAll("up", "k", "k", "k", "k", "k")
	require.Equal(t, 3, rig.state.list.cursor, "back on Catppuccin Mocha")

	rig.state.focus = focusAppearance
	rig.applied = nil

	cmd, handled := rig.pressAll("right", "right")
	assert.True(t, handled)
	assert.Nil(t, cmd)
	assert.Equal(t, themePick{name: "catppuccin", mode: appearanceLight}, rig.state.pick)
	assert.Equal(t, 4, rig.state.list.cursor, "light moves to Catppuccin Latte")
	assert.Equal(t, []string{"catppuccin/dark", "catppuccin/light"}, rig.applied)

	cmd, handled = rig.pressAll("right")
	assert.True(t, handled)
	assert.Nil(t, cmd, "light is the last choice")

	cmd, _ = rig.pressAll("h", "h")
	require.NotNil(t, cmd)
	assert.Equal(t, tea.RequestBackgroundColor(), cmd(), "auto asks for the terminal background")
	assert.Equal(t, 3, rig.state.list.cursor, "auto on a dark terminal is Catppuccin Mocha")

	rig.state.detect(theme.Light)
	assert.Equal(t, 4, rig.state.list.cursor, "a light terminal moves auto to Catppuccin Latte")

	_, handled = rig.pressAll("space")
	assert.False(t, handled)
}

// TestSettingsKeep covers enter keeping the pick and writing both settings, enter with nothing
// new writing nothing, and a failed write coming back wrapped in the saved message.
func TestSettingsKeep(t *testing.T) {
	t.Parallel()

	rig := newBoardRig(t)

	cmd, handled := rig.pressAll("enter")
	assert.True(t, handled)
	assert.Nil(t, cmd, "the kept pick is not written again")

	rig.pressAll("down", "down", "down")

	cmd, _ = rig.pressAll("enter")
	require.NotNil(t, cmd)
	assert.Equal(t, settingsSavedMsg{err: nil}, cmd())
	assert.Equal(t, []string{"ui.theme=catppuccin", "ui.appearance=auto"}, rig.store.writes)
	assert.Equal(t, themePick{name: "catppuccin", mode: appearanceAuto}, rig.state.kept)

	_, handled = rig.pressAll("esc")
	assert.False(t, handled, "esc with nothing to put back is left to the parent")

	failed := errors.New("disk full")
	rig.store.err = failed

	rig.pressAll("j")

	cmd, _ = rig.pressAll("enter")
	require.NotNil(t, cmd)

	msg, ok := cmd().(settingsSavedMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.err, failed)
	assert.Contains(t, msg.err.Error(), "keep theme")
}

// TestSettingsRevert covers esc putting back the kept pick, its theme and appearance, and
// painting with it once.
func TestSettingsRevert(t *testing.T) {
	t.Parallel()

	rig := newBoardRig(t)
	rig.pressAll("down", "down", "down", "down")

	rig.state.focus = focusAppearance
	rig.pressAll("left")
	require.Equal(t, themePick{name: "catppuccin", mode: appearanceDark}, rig.state.pick)
	rig.applied = nil

	cmd, handled := rig.pressAll("esc")
	assert.Nil(t, cmd)
	assert.True(t, handled)
	assert.Equal(t, themePick{name: "gofi", mode: appearanceAuto}, rig.state.pick)
	assert.Equal(t, appearanceAuto, rig.state.chosen)
	assert.Equal(t, 0, rig.state.list.cursor)
	assert.Equal(t, []string{"gofi/auto"}, rig.applied)
	assert.Empty(t, rig.store.writes)
	assert.False(t, rig.state.revert(), "nothing is left to put back")
}

// TestSettingsResize covers the theme list fitting the panel, paging by the rows that fit and
// scrolling to keep the cursor in view.
func TestSettingsResize(t *testing.T) {
	t.Parallel()

	builtin, err := theme.Builtin()
	require.NoError(t, err)

	last := len(builtin) - 1
	rig := newSettingsRig(t, builtin, themePick{name: "gofi", mode: appearanceDark})
	rig.state.resize(29)
	require.Equal(t, 15, rig.state.rows)
	require.Less(t, last, 2*15, "two pages reach the last theme")

	rig.pressAll("pgdown", "pgdown")
	assert.Equal(t, last, rig.state.list.cursor, "two pages from the top end on the last theme")
	assert.Equal(t, last-15+1, rig.state.list.offset)

	rig.state.resize(17)
	assert.Equal(t, 3, rig.state.rows)
	assert.Equal(t, last-3+1, rig.state.list.offset)

	assert.Equal(t, 1, themeRows(5, 24), "at least one row shows")
}

// TestSettingsPreviewPaintsTheCursorTheme covers every built-in theme the cursor lands on being
// the theme the parent paints with, resolving each preview as the model's repaint does, under
// each appearance on a dark and a light terminal.
func TestSettingsPreviewPaintsTheCursorTheme(t *testing.T) {
	t.Parallel()

	builtin, err := theme.Builtin()
	require.NoError(t, err)

	// tests lists the kept appearance and the terminal's appearance.
	tests := []struct {
		mode     string
		detected theme.Appearance
	}{
		{appearanceAuto, theme.Dark},
		{appearanceAuto, theme.Light},
		{appearanceDark, theme.Light},
		{appearanceLight, theme.Dark},
	}

	for _, tt := range tests {
		t.Run(tt.mode+" on "+tt.detected.String(), func(t *testing.T) {
			t.Parallel()

			rig := newSettingsRig(t, builtin, themePick{name: "gofi", mode: tt.mode})
			rig.state.detect(tt.detected)

			for rig.state.list.cursor < len(builtin)-1 {
				rig.pressAll("j")

				name, mode, _ := strings.Cut(rig.applied[len(rig.applied)-1], "/")
				forced := map[string]theme.Appearance{appearanceDark: theme.Dark, appearanceLight: theme.Light}[mode]

				painted, resolveErr := theme.Resolve(builtin, name, cmp.Or(forced, tt.detected))
				require.NoError(t, resolveErr)
				assert.Equal(t, builtin[rig.state.list.cursor].ID, painted.ID, "preview %s/%s", name, mode)
			}
		})
	}
}
