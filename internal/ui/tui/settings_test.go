// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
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

// TestSettingsResize covers the theme list fitting the panel, at most nine rows of it, paging by
// the rows that show and scrolling to keep the cursor in view.
func TestSettingsResize(t *testing.T) {
	t.Parallel()

	builtin, err := theme.Builtin()
	require.NoError(t, err)

	last := len(builtin) - 1
	rig := newSettingsRig(t, builtin, themePick{name: "gofi", mode: appearanceDark})
	rig.state.resize(29)
	require.Equal(t, themeListRows, rig.state.rows, "the list shows at most nine rows, though more fit")
	require.Less(t, last, 3*themeListRows, "three pages reach the last theme")

	rig.pressAll("pgdown", "pgdown", "pgdown")
	assert.Equal(t, last, rig.state.list.cursor, "three pages from the top end on the last theme")
	assert.Equal(t, last-themeListRows+1, rig.state.list.offset)

	rig.state.resize(17)
	assert.Equal(t, 3, rig.state.rows)
	assert.Equal(t, last-3+1, rig.state.list.offset)

	assert.Equal(t, 1, themeRows(5, 24), "at least one row shows")
}

// TestSettingsSectionList covers the section list: esc in a section goes back to it, the list
// keys show the section under its cursor, which names the breadcrumb, left does nothing, right
// and enter open the section's controls, the Appearance section on its theme list, and esc
// there is left to the parent, which closes the view.
func TestSettingsSectionList(t *testing.T) {
	t.Parallel()

	rig := newBoardRig(t)
	assert.Equal(t, appearanceTitle, rig.state.crumb())
	assert.Equal(t, focusThemes, rig.state.paneFocus())

	_, used := rig.pressAll("esc")
	require.True(t, used)
	require.True(t, rig.state.listFocus)
	assert.Equal(t, settingsFocus(0), rig.state.paneFocus(), "no control of the section has focus")

	rig.pressAll("up", "up")
	assert.Equal(t, sectionPlayback, rig.state.section)
	assert.Equal(t, "Playback", rig.state.crumb())

	rig.pressAll("up")
	assert.Equal(t, sectionPlayback, rig.state.section, "the list stops at its first section")

	_, used = rig.pressAll("left")
	assert.True(t, used, "left does nothing in the list")
	assert.True(t, rig.state.listFocus)

	rig.pressAll("right")
	assert.False(t, rig.state.listFocus)
	assert.Equal(t, sectionPlayback, rig.state.section)

	rig.pressAll("esc", "G")
	assert.Equal(t, sectionAdvanced, rig.state.section)

	rig.pressAll("k", "k", "k", "k", "enter")
	assert.Equal(t, sectionAppearance, rig.state.section)
	assert.False(t, rig.state.listFocus)
	assert.Equal(t, focusThemes, rig.state.focus)

	rig.pressAll("esc")

	cmd, used := rig.pressAll("esc")
	assert.Nil(t, cmd)
	assert.False(t, used, "esc in the list is left to the parent")

	_, used = rig.pressAll("space")
	assert.False(t, used)
}

// TestSettingsShowSection covers what a section reads as it shows: the Scrobbling section reads
// the links each time, the Notifications section runs the desktop check the first time alone,
// and a section shown already reads nothing.
func TestSettingsShowSection(t *testing.T) {
	t.Parallel()

	rig := newBoardRig(t)
	rig.state.live = boardLive(t)
	rig.state.live.links = &fakeLinks{statuses: nil, err: nil}
	rig.state.live.probe = func(context.Context) (string, error) { return "dunst 1.12.2", nil }

	links, ok := rig.state.showSection(sectionScrobbling)().(scrobbleLinksMsg)
	require.True(t, ok)
	require.NoError(t, links.err)

	assert.Nil(t, rig.state.showSection(sectionScrobbling), "the shown section reads nothing again")

	checked, ok := rig.state.showSection(sectionNotifications)().(desktopCheckedMsg)
	require.True(t, ok)
	assert.Equal(t, "session bus, notifications by dunst 1.12.2", checked.check.Detail)

	rig.state.showSection(sectionAdvanced)
	assert.Nil(t, rig.state.showSection(sectionNotifications), "the check runs once")
	assert.NotNil(t, rig.state.showSection(sectionScrobbling), "the links are read each time")
}

// TestSettingsLinesKeepTheCursor covers the cursor of a section whose lines shrank, such as a
// folder removed elsewhere, staying on the last line it stops on, and the Appearance section,
// which draws its own lines.
func TestSettingsLinesKeepTheCursor(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-library-120x36")
	rig.state.stops[sectionLibrary] = 40

	lines := rig.state.lines()
	assert.Equal(t, len(paneStops(lines))-1, rig.state.stop())

	rig.state.section = sectionAppearance
	assert.Nil(t, rig.state.lines())
}
