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
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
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

// errFake is a failure the tests hand the fakes.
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
// edits what the view reads, writes and drives before it is built.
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
// Each change edits what the view reads, writes and drives before it is built.
func newBoardRig(t *testing.T, changes ...func(deps *Deps)) *settingsRig {
	t.Helper()

	return newSettingsRig(t, settings.Themes(t), theme.Pick{Name: "gofi", Mode: theme.ModeAuto}, changes...)
}

// pressAll sends key presses, as [tea.KeyPressMsg.String] names them, to the view and returns
// the last result.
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

// press sends keys to the view in turn and runs what each starts. It lands the writes and reads
// back in the view and returns every other message the keys led to.
func (r *sectionRig) press(t *testing.T, keys ...string) []tea.Msg {
	t.Helper()

	others := make([]tea.Msg, 0, len(keys))

	for _, key := range keys {
		cmd, _ := r.state.Key(key, "")
		others = append(others, r.land(t, cmd)...)
	}

	return others
}

// land runs a command and lands its writes and reads in the view. It returns every other message
// the command led to.
func (r *sectionRig) land(t *testing.T, cmd tea.Cmd) []tea.Msg {
	t.Helper()

	var others []tea.Msg

	for _, msg := range runCmds(cmd) {
		switch msg := msg.(type) {
		case WrittenMsg:
			require.NoError(t, msg.Err)
			r.state.landWritten(&msg)
		case ReadMsg:
			r.state.landValues(&msg)
		default:
			others = append(others, msg)
		}
	}

	return others
}

// keptRowStyle returns the style the board's Settings view draws the name of the kept theme in,
// with the theme list's cursor on it.
func keptRowStyle(t *testing.T, rig *settingsRig) string {
	t.Helper()

	return designtest.StyleAt(t, strings.Split(drawBoardSettings(t, rig).Render(), "\n")[7], "gofi Dark")
}

// themesFocused returns the style of the theme list's cursor row while the list has focus.
func themesFocused(t *testing.T) string {
	t.Helper()

	return designtest.StyleCode(t, designtest.Palette(t).CursorBold)
}

// themesAway returns the style of the theme list's cursor row while no control of the Appearance
// section has focus.
func themesAway(t *testing.T) string {
	t.Helper()

	return designtest.StyleCode(t, designtest.Palette(t).Style(theme.Text, theme.SurfaceAlt, true))
}

// runCmds runs a command and each command of a batch. It returns the messages they deliver,
// leaving out nil ones.
func runCmds(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}

	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		var msgs []tea.Msg

		for _, each := range batch {
			msgs = append(msgs, runCmds(each)...)
		}

		return msgs
	}

	if msg == nil {
		return nil
	}

	return []tea.Msg{msg}
}

// TestSettingsRows covers the view's rows as the shared keys see them: no row they act on, and no
// favorite's mark.
func TestSettingsRows(t *testing.T) {
	t.Parallel()

	rig := newSettingsRig(t, settings.Themes(t), theme.Pick{Name: "gofi", Mode: theme.ModeAuto})

	_, ok := rig.state.Focused()
	assert.False(t, ok)
	assert.Empty(t, rig.state.Marked(nil))
	assert.Nil(t, rig.state.Art(layout.Rect{}))
	assert.Equal(t, []string{caption.SettingsLabel, rig.state.Crumb()}, rig.state.Crumbs())
}

// TestSettingsSectionList covers the section list. Esc in a section goes back to it. The list
// keys show the section under its cursor, which names the breadcrumb. Left does nothing. Right
// and enter open the section's controls, the Appearance section on its theme list. Esc there is
// left to the parent, which closes the view.
func TestSettingsSectionList(t *testing.T) {
	t.Parallel()

	rig := newBoardRig(t)
	assert.Equal(t, caption.AppearanceCopy, rig.state.Crumb())
	assert.Equal(t, themesFocused(t), keptRowStyle(t, rig), "the theme list has focus")

	_, used := rig.pressAll("esc")
	require.True(t, used)
	require.True(t, rig.state.listFocus)
	assert.Equal(t, themesAway(t), keptRowStyle(t, rig), "no control of the section has focus")

	rig.pressAll("up", "up")
	assert.Equal(t, SectionPlayback, rig.state.section)
	assert.Equal(t, "Playback", rig.state.Crumb())

	rig.pressAll("up")
	assert.Equal(t, SectionPlayback, rig.state.section, "the list stops at its first section")

	_, used = rig.pressAll("left")
	assert.True(t, used, "left does nothing in the list")
	assert.True(t, rig.state.listFocus)

	rig.pressAll("right")
	assert.False(t, rig.state.listFocus)
	assert.Equal(t, SectionPlayback, rig.state.section)

	rig.pressAll("esc", "G")
	assert.Equal(t, SectionAdvanced, rig.state.section)

	rig.pressAll("k", "k", "k", "k", "enter")
	assert.Equal(t, SectionAppearance, rig.state.section)
	assert.False(t, rig.state.listFocus)
	assert.Equal(t, themesFocused(t), keptRowStyle(t, rig), "enter focuses the theme list")

	rig.pressAll("esc")

	cmd, used := rig.pressAll("esc")
	assert.Nil(t, cmd)
	assert.False(t, used, "esc in the list is left to the parent")

	_, used = rig.pressAll("space")
	assert.False(t, used)
}

// TestSettingsShowSection covers what a section reads as it shows. The Scrobbling section reads
// the links each time. The Desktop section runs the desktop check the first time alone. A section
// shown already reads nothing.
func TestSettingsShowSection(t *testing.T) {
	t.Parallel()

	rig := newBoardRig(t, func(deps *Deps) {
		boardLive(t, deps, "")
		deps.Links = &settings.ScrobbleLinks{Statuses: nil, Err: nil}
		deps.Probe = settings.BoardProbe
	})

	links, ok := rig.state.showSection(SectionScrobbling)().(scrobbling.LinksMsg)
	require.True(t, ok)
	require.NoError(t, links.Err)

	assert.Nil(t, rig.state.showSection(SectionScrobbling), "the shown section reads nothing again")

	checked, ok := rig.state.showSection(SectionDesktop)().(tea.BatchMsg)
	require.True(t, ok, "the check and the terminals")

	for _, read := range checked {
		_, ok = rig.state.Update(read())
		require.True(t, ok)
	}

	assert.Equal(t, settings.BoardDesktop, labelOf(rig.state.desktop.Lines(""), statusLabel).Value.Text)

	rig.state.showSection(SectionAdvanced)
	assert.Nil(t, rig.state.showSection(SectionDesktop), "the check runs once")
	assert.NotNil(t, rig.state.showSection(SectionScrobbling), "the links are read each time")
}

// TestSettingsLinesKeepTheCursor covers the cursor of a section whose lines shrank, such as when a
// folder is removed elsewhere. The cursor stays on the last line it stops on. The test also
// covers the Appearance section, which draws its own lines.
func TestSettingsLinesKeepTheCursor(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-library-120x36")
	rig.state.stops[SectionLibrary] = 40

	lines := rig.state.lines()
	assert.Equal(t, len(pane.Stops(lines))-1, rig.state.stop())

	rig.state.section = SectionAppearance
	assert.Nil(t, rig.state.lines())
}

// TestListing covers what the caller reads of the view: the breadcrumb's section, the theme
// under the cursor and none in an empty list, the music folders, and how a service is linked.
func TestListing(t *testing.T) {
	t.Parallel()

	state := settingsBoardState(t, "settings-scrobbling-120x36")
	assert.Equal(t, "Scrobbling", state.Crumb())

	current, ok := state.appearance.Current()
	require.True(t, ok)
	assert.Equal(t, "gofi-dark", current.ID)

	_, ok = newSettingsRig(t, nil, theme.Pick{Name: "gofi", Mode: theme.ModeAuto}).state.appearance.Current()
	assert.False(t, ok, "an empty list has no theme under the cursor")

	assert.Equal(t, []string{filepath.Join(xdg.Home, "Music"), settings.BoardNASFolder}, state.library.Folders())

	status := state.scrobbling.Link(scrobble.ListenBrainz)
	assert.True(t, status.Linked)
	assert.Equal(t, settings.BoardUser, status.User)
	assert.Zero(t, status.Queued)

	assert.False(t, state.scrobbling.Link(scrobble.Lastfm).Linked)
}
