// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	sourcesview "github.com/nicholas-fedor/gofi/internal/tui/panel/sources"

	tea "charm.land/bubbletea/v2"
	"github.com/adrg/xdg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/desktop/platform"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/settings/scrobbling"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// settingsRig is a Settings view wired to fakes.
type settingsRig struct {
	// state is the view.
	state *State
	// kept records each pick the view kept, in order.
	kept []theme.Pick
	// applied records each pick the view painted with, as name/mode.
	applied []string
}

// sectionRig is the Settings view of a settings section board over a parsing store.
type sectionRig struct {
	// state is the view.
	state *State
	// store records the writes.
	store *settings.Store
	// view is the Sources view the Settings view reads.
	view *sourcesview.State
}

// keptMsg is what the rig's keep of a pick delivers.
type keptMsg struct {
	// pick is the pick kept.
	pick theme.Pick
}

// Board sources, and the height of the main panel on the settings boards.
const (
	// localName is the name of the local files.
	localName = "Local"
	// boardServerName is the name of the Navidrome server the boards list.
	boardServerName = "Navidrome"
	// settingsPanelHeight is the height of the main panel on the board.
	settingsPanelHeight = 29
)

// errFake is a failure the tests give the fakes.
var errFake = errors.New("fake failure")

// TestMain points the home and XDG directories at a temporary directory, since the tests that run
// the whole TUI open a session under them.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// newSettingsRig returns the Settings view of themes with kept as the kept pick, on a dark
// terminal.
//
// The view keeps picks in the rig and runs its calls at once under the test's context. Each change
// edits what the view reads, writes, and drives before it is built.
//
// Parameters:
//   - t: the test.
//   - themes: the themes to list.
//   - kept: the kept pick.
//   - changes: edit the view's dependencies.
//
// Returns:
//   - *settingsRig: the rig.
func newSettingsRig(t *testing.T, themes []*theme.Theme, kept theme.Pick, changes ...func(deps *Deps)) *settingsRig {
	t.Helper()

	rig := &settingsRig{state: nil, kept: nil, applied: nil}
	deps := &Deps{
		Store: nil, Lister: nil, Links: nil, Sources: nil, Scrobble: nil, Probe: nil, Platform: platform.Features{Integrations: true, Attach: true},
		Exporter: nil, KeepPick: func(pick theme.Pick) tea.Cmd {
			rig.kept = append(rig.kept, pick)

			return func() tea.Msg { return keptMsg{pick: pick} }
		},
		ServiceName: serviceName,
		Apply:       func(name, mode string) { rig.applied = append(rig.applied, name+"/"+mode) },
		Dirs:        settings.BoardDirs(), LogLevel: "", Output: settings.BoardOutput(),
		Kept: kept, Themes: themes, Detected: theme.Dark,
	}

	for _, change := range changes {
		change(deps)
	}

	rig.state = New(&view.Runtime{Ctx: t.Context(), Run: designtest.Run(t)}, deps)

	return rig
}

// newBoardRig returns the Settings view the board shows, with the board's themes and gofi kept on
// auto.
//
// Each change edits what the view reads, writes, and drives before it is built.
//
// Parameters:
//   - t: the test.
//   - changes: edit the view's dependencies.
//
// Returns:
//   - *settingsRig: the rig.
func newBoardRig(t *testing.T, changes ...func(deps *Deps)) *settingsRig {
	t.Helper()

	return newSettingsRig(t, settings.Themes(t), theme.Pick{Name: "gofi", Mode: theme.ModeAuto}, changes...)
}

// pressAll sends key presses to the view and returns the last result.
//
// Parameters:
//   - keys: the keys' names.
//
// Returns:
//   - tea.Cmd: the last key's command.
//   - bool: whether the view took the last key.
func (r *settingsRig) pressAll(keys ...string) (tea.Cmd, bool) {
	var (
		cmd     tea.Cmd
		handled bool
	)

	for _, key := range keys {
		cmd, handled = r.state.Key(key, "")
	}

	return cmd, handled
}

// newSectionRig returns the Settings view a settings section board shows, writing to a parsing
// store. Its calls run at once under the test's context.
//
// Parameters:
//   - t: the test.
//   - board: the board's name.
//
// Returns:
//   - *sectionRig: the rig.
func newSectionRig(t *testing.T, board string) *sectionRig {
	t.Helper()

	rig := &sectionRig{state: nil, store: settings.NewSettingsStore(), view: nil}
	rig.state = settingsBoardState(t, board, func(deps *Deps) {
		view, ok := deps.Sources.(*sourcesview.State)
		require.True(t, ok)

		rig.view = view
	})
	rig.state.store = rig.store

	return rig
}

// press sends keys to the view one after another and runs what each starts. It gives the view the
// outcomes of the writes and reads, and returns every other message the keys led to.
//
// Parameters:
//   - t: the test.
//   - keys: the keys' names.
//
// Returns:
//   - []tea.Msg: the other messages, in order.
func (r *sectionRig) press(t *testing.T, keys ...string) []tea.Msg {
	t.Helper()

	others := make([]tea.Msg, 0, len(keys))

	for _, key := range keys {
		cmd, _ := r.state.Key(key, "")
		others = append(others, r.land(t, cmd)...)
	}

	return others
}

// land runs a command and gives the view the outcomes of its writes and reads, and returns every
// other message the command led to.
//
// Parameters:
//   - t: the test.
//   - cmd: the command, or nil.
//
// Returns:
//   - []tea.Msg: the other messages, in order.
func (r *sectionRig) land(t *testing.T, cmd tea.Cmd) []tea.Msg {
	t.Helper()

	var others []tea.Msg

	for _, msg := range designtest.RunCmds(cmd) {
		switch msg := msg.(type) {
		case writtenMsg:
			require.NoError(t, msg.Err)
			r.state.landWritten(&msg)
		case readMsg:
			r.state.landValues(&msg)
		default:
			others = append(others, msg)
		}
	}

	return others
}

// keptRowStyle returns the style the board's Settings view draws the name of the kept theme in,
// with the theme list's cursor on it.
//
// Parameters:
//   - t: the test.
//   - rig: the rig.
//
// Returns:
//   - string: the style's escape sequence.
func keptRowStyle(t *testing.T, rig *settingsRig) string {
	t.Helper()

	return designtest.StyleAt(t, strings.Split(drawBoardSettings(t, rig).Render(), "\n")[7], "gofi Dark")
}

// themesFocused returns the style of the theme list's cursor row while the list has focus.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - string: the style's escape sequence.
func themesFocused(t *testing.T) string {
	t.Helper()

	return designtest.StyleCode(t, designtest.Palette(t).CursorBold)
}

// themesAway returns the style of the theme list's cursor row while no control of the Appearance
// section has focus.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - string: the style's escape sequence.
func themesAway(t *testing.T) string {
	t.Helper()

	return designtest.StyleCode(t, designtest.Palette(t).Style(theme.Text, theme.SurfaceAlt, true))
}

// TestSettingsRows covers the shared keys finding no row to act on in the view, and no favorite's
// mark.
func TestSettingsRows(t *testing.T) {
	t.Parallel()

	rig := newSettingsRig(t, settings.Themes(t), theme.Pick{Name: "gofi", Mode: theme.ModeAuto})

	_, ok := rig.state.Focused()
	assert.False(t, ok)
	assert.Empty(t, rig.state.Marked(nil))
	assert.Nil(t, rig.state.Art(layout.Rect{}))
	assert.Equal(t, []string{caption.SettingsLabel, rig.state.crumb()}, rig.state.Crumbs())
}

// TestSettingsSectionList covers the section list.
//
// Esc in a section goes back to it. The list keys show the section under its cursor, whose name is
// the breadcrumb. Right and enter open the section's controls, and left does nothing. The
// Appearance section opens on its theme list, where esc is left to the parent, which closes the
// view.
func TestSettingsSectionList(t *testing.T) {
	t.Parallel()

	rig := newBoardRig(t)
	assert.Equal(t, caption.AppearanceCopy, rig.state.crumb())
	assert.Equal(t, themesFocused(t), keptRowStyle(t, rig), "the theme list has focus")

	_, used := rig.pressAll("esc")
	require.True(t, used)
	require.True(t, rig.state.listFocus)
	assert.Equal(t, themesAway(t), keptRowStyle(t, rig), "no control of the section has focus")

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
	assert.Equal(t, sectionLog, rig.state.section)

	rig.pressAll("k", "k", "k", "k", "k", "enter")
	assert.Equal(t, sectionAppearance, rig.state.section)
	assert.False(t, rig.state.listFocus)
	assert.Equal(t, themesFocused(t), keptRowStyle(t, rig), "enter focuses the theme list")

	rig.pressAll("esc")

	cmd, used := rig.pressAll("esc")
	assert.Nil(t, cmd)
	assert.False(t, used, "esc in the list is left to the parent")

	_, used = rig.pressAll("space")
	assert.False(t, used)
}

// TestSettingsShowSection covers what a section reads as it shows. The Scrobbling section reads the
// links each time, and the Desktop section runs the desktop check the first time alone. A section
// shown already reads nothing.
func TestSettingsShowSection(t *testing.T) {
	t.Parallel()

	rig := newBoardRig(t, func(deps *Deps) {
		boardLive(t, deps, "")
		deps.Links = &settings.ScrobbleLinks{Statuses: nil, Err: nil}
		deps.Probe = settings.BoardProbe
	})

	links, ok := rig.state.showSection(sectionScrobbling)().(scrobbling.LinksMsg)
	require.True(t, ok)
	require.NoError(t, links.Err)

	assert.Nil(t, rig.state.showSection(sectionScrobbling), "the shown section reads nothing again")

	checked, ok := rig.state.showSection(sectionDesktop)().(tea.BatchMsg)
	require.True(t, ok, "the check and the terminals")

	for _, read := range checked {
		_, ok = rig.state.Update(read())
		require.True(t, ok)
	}

	assert.Equal(t, settings.BoardDesktop, labelOf(rig.state.desktop.Lines(""), statusLabel).Value.Text)

	rig.state.showSection(sectionAdvanced)
	assert.Nil(t, rig.state.showSection(sectionDesktop), "the check runs once")
	assert.NotNil(t, rig.state.showSection(sectionScrobbling), "the links are read each time")
}

// TestOpenSection covers another part of the TUI opening the view on a section, with the focus on
// its controls. A section the view does not know opens the Library section.
func TestOpenSection(t *testing.T) {
	t.Parallel()

	// tests lists each section asked for with the one that shows.
	tests := []struct {
		// name names the case.
		name string
		// asked is the section asked for.
		asked view.SettingsSection
		// want is the section that shows.
		want section
	}{
		{name: "library", asked: view.SettingsLibrary, want: sectionLibrary},
		{name: "scrobbling", asked: view.SettingsScrobbling, want: sectionScrobbling},
		{name: "unknown", asked: 9, want: sectionLibrary},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rig := newBoardRig(t, func(deps *Deps) {
				boardLive(t, deps, "")
				deps.Links = &settings.ScrobbleLinks{Statuses: nil, Err: nil}
			})

			rig.state.OpenSection(tt.asked)
			assert.Equal(t, tt.want, rig.state.section)
			assert.False(t, rig.state.listFocus, "the focus is on the section's controls")
		})
	}
}

// TestSettingsLinesKeepTheCursor covers the cursor of a section whose lines shrank, such as when a
// folder is removed elsewhere. The cursor stays on the last line it stops on. The test also covers
// the Appearance section, which draws its own lines.
func TestSettingsLinesKeepTheCursor(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-library-120x36")
	rig.state.stops[sectionLibrary] = 40

	lines := rig.state.lines()
	assert.Equal(t, len(pane.Stops(lines))-1, rig.state.stop())

	rig.state.section = sectionAppearance
	assert.Nil(t, rig.state.lines())
}

// TestListing covers what the caller reads of the view:
//   - the breadcrumb's section.
//   - the theme under the cursor, and none in an empty list.
//   - the music folders.
//   - how a service is linked.
func TestListing(t *testing.T) {
	t.Parallel()

	state := settingsBoardState(t, "settings-scrobbling-120x36")
	assert.Equal(t, "Scrobbling", state.crumb())

	assert.Equal(t, []string{filepath.Join(xdg.Home, "Music"), settings.BoardNASFolder}, state.Values().Folders())

	links := state.scrobbling.Lines("")
	assert.Equal(t, "linked as "+settings.BoardUser+" · 0 queued", labelOf(links, "ListenBrainz").Value.Text)
	assert.Equal(t, "not linked", labelOf(links, "Last.fm").Value.Text)

	state.showSection(sectionAppearance)
	assert.Equal(t, "● gofi Dark dark", current(t, state))

	full, empty := newBoardRig(t), newSettingsRig(t, nil, theme.Pick{Name: "gofi", Mode: theme.ModeAuto})

	for _, rig := range []*settingsRig{full, empty} {
		rig.state.showSection(sectionAppearance)
		rig.state.listFocus = false
		rig.state.appearance.FocusThemes()
	}

	edit, handled := full.pressAll(keymap.Edit)
	assert.True(t, handled)
	assert.NotNil(t, edit, "the theme under the cursor opens in the editor")

	_, ok := cursorTheme(t, empty.state)
	assert.False(t, ok, "an empty list has no theme under the cursor")

	edit, handled = empty.pressAll(keymap.Edit)
	assert.True(t, handled)
	assert.Nil(t, edit, "an empty list has no theme under the cursor to edit")
}
