// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/adrg/xdg"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/desktop/platform"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	settingstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/settings/scrobbling"
	sourcesview "github.com/nicholas-fedor/gofi/internal/tui/panel/sources"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// listLineup is a lineup that lists the sources from memory and counts nothing. It takes in a
// change of a source's search, which the Sources section makes through the Sources view.
type listLineup struct {
	// list holds the sources, in display order.
	list []sourcecard.Source
}

// fakeReports holds a scrobbler's latest report.
type fakeReports struct {
	// report is the latest report.
	report scrobble.Report
}

// The fakes implement [sourcesview.Lineup] and [scrobbling.Reporter].
var (
	_ sourcesview.Lineup  = (*listLineup)(nil)
	_ scrobbling.Reporter = (*fakeReports)(nil)
)

// Report returns the latest report.
//
// Returns:
//   - scrobble.Report: the report.
func (f *fakeReports) Report() scrobble.Report {
	return f.report
}

// Add adds nothing, since the sections add no source.
func (*listLineup) Add(*source.Connection) {}

// Albums counts nothing.
//
// Returns:
//   - int: always 0.
//   - bool: always false.
func (*listLineup) Albums(string) (int, bool) { return 0, false }

// Connection finds no source, since the sections list no connection.
//
// Returns:
//   - source.Connection: always the zero Connection.
//   - bool: always false.
func (*listLineup) Connection(string) (source.Connection, bool) { return source.Connection{}, false }

// Drop removes nothing.
//
// Returns:
//   - bool: always false.
func (*listLineup) Drop(string) bool { return false }

// MarkInSearch records whether a search of every source includes the source with a key.
//
// Parameters:
//   - key: the source's key.
//   - on: whether a search includes it.
func (l *listLineup) MarkInSearch(key string, on bool) {
	for i := range l.list {
		if l.list[i].Key == key {
			l.list[i].InSearch = on
		}
	}
}

// Noted records nothing.
func (*listLineup) Noted(string, error) {}

// Playlists counts nothing.
//
// Returns:
//   - int: always 0.
//   - bool: always false.
func (*listLineup) Playlists(string) (int, bool) { return 0, false }

// Replace replaces nothing and reports no active source.
//
// Returns:
//   - bool: always false.
func (*listLineup) Replace(*source.Connection) bool { return false }

// Sources returns the sources, in display order.
//
// Returns:
//   - []sourcecard.Source: a copy of the sources.
func (l *listLineup) Sources() []sourcecard.Source { return slices.Clone(l.list) }

// Tallied counts nothing.
func (*listLineup) Tallied(string, int) {}

// settingsBoardState returns the Settings view a settings section board shows.
//
// The view opens on the board's section with its controls in focus and the cursor on the board's
// row. It holds the board's settings, links, and desktop check. It holds what the rest of the TUI
// keeps as the boards show it, such as the sources of the Sources board.
//
// Each change edits what the view reads, writes, and drives before it is built.
//
// Parameters:
//   - t: the test.
//   - board: the board's name.
//   - changes: edit the view's dependencies.
//
// Returns:
//   - *State: the view.
func settingsBoardState(t *testing.T, board string, changes ...func(deps *Deps)) *State {
	t.Helper()

	live := func(deps *Deps) { boardLive(t, deps, board) }
	state := newBoardRig(t, append([]func(deps *Deps){live}, changes...)...).state
	state.Resize(layout.Rect{Col: 0, Row: 0, Width: settingsPanelWidth, Height: settingsPanelHeight})

	sections := map[string]struct {
		section section
		stop    int
	}{
		"playback": {sectionPlayback, 1}, "library": {sectionLibrary, 2}, "sources": {sectionSources, 4},
		"scrobbling": {sectionScrobbling, 2}, "desktop": {sectionDesktop, 0},
		"advanced": {sectionAdvanced, 0},
	}

	name := strings.TrimPrefix(strings.SplitN(board, "-120x36", 2)[0], "settings-")
	at, ok := sections[name]
	require.True(t, ok, "board %s", board)

	state.section, state.listFocus = at.section, false
	state.stops[at.section] = at.stop

	state.landValues(&readMsg{Err: nil, values: settingstest.Values()})
	state.Update(state.scrobbling.LoadLinks()())

	if board == "settings-scrobbling-120x36-link-listenbrainz" {
		state.stops[sectionScrobbling] = 0
	}

	for _, msg := range designtest.RunCmds(state.desktop.Show()) {
		state.Update(msg)
	}

	return state
}

// boardLive gives a view's dependencies what the settings section boards show that the rest of the
// TUI keeps.
//
// The sources are those of the Sources board, with Jellyfin not checked yet. The music folders are
// kept current as the Library board says.
//
// ListenBrainz is linked as nick and Last.fm is not, except on the board that links ListenBrainz.
// The scrobbler has reported nothing, and the output is a device with an empty backend. gofi's
// directories are under the home directory, and the log level is info.
//
// Parameters:
//   - t: the test.
//   - deps: the dependencies to fill.
//   - board: the board's name.
func boardLive(t *testing.T, deps *Deps, board string) {
	t.Helper()

	log := zerolog.Nop()
	lineup := &listLineup{list: boardSources()}
	admin := accountstest.NewSourceAdmin()
	view := sourcesview.New(&panelview.Runtime{Ctx: t.Context(), Run: designtest.Run(t)}, sourcesview.Deps{
		Lineup: lineup, Accounts: admin, Backend: admin, Folders: admin, Log: &log, Kinds: nil,
		Declarer: &accountstest.Accounts{},
	})
	view.Watch(&source.WatchStatus{
		Folders: []source.WatchedFolder{
			{Root: filepath.Join(xdg.Home, "Music"), State: source.FolderWatched},
			{Root: settingstest.BoardNASFolder, State: source.FolderPolled},
		},
		PollEvery: 15 * time.Minute, Watching: false, Missing: false,
	})

	links := settingstest.BoardLinks()
	if board == "settings-scrobbling-120x36-link-listenbrainz" {
		links[0] = scrobble.Status{Service: scrobble.ListenBrainz, User: "", Queued: 0, Linked: false}
	}

	deps.Sources, deps.Links = view, &settingstest.ScrobbleLinks{Statuses: links, Err: nil}
	deps.Probe, deps.Terminals = settingstest.BoardProbe, settingstest.BoardTerminals{}
	deps.Scrobble = &fakeReports{report: scrobble.Report{Stream: "", Services: nil, Entry: 0}}
	deps.Output, deps.Dirs, deps.LogLevel = settingstest.BoardOutput(), settingstest.BoardDirs(),
		settingstest.BoardLogLevel
}

// boardSources returns the sources that the Sources board lists. The local files and Navidrome are
// connected and in search, Jellyfin is in search and not checked yet, and Plex is out of search
// with its credentials missing.
//
// Returns:
//   - []sourcecard.Source: the sources.
func boardSources() []sourcecard.Source {
	return []sourcecard.Source{
		{
			Test: nil, Err: nil, Key: source.LocalKey, Name: localName, Kind: source.LocalKey, Host: "",
			Status: source.StatusConnected, InSearch: true, Local: true,
		},
		{
			Test: nil, Err: nil, Key: accountstest.JellyfinKey, Name: "Jellyfin", Kind: accounts.KindJellyfin, Label: "Jellyfin",
			Host: "", Status: source.StatusUnchecked, InSearch: true, Local: false,
		},
		{
			Test: nil, Err: nil, Key: designtest.ServerKey, Name: boardServerName, Kind: accounts.KindSubsonic, Label: "Subsonic",
			Host: "", Status: source.StatusConnected, InSearch: true, Local: false,
		},
		{
			Test: nil, Err: fmt.Errorf("connect Plex: %w: %w", source.ErrSignIn, secrets.ErrNotFound),
			Key: accountstest.PlexKey, Name: "Plex", Kind: accounts.KindPlex, Label: "Plex", Host: "", Status: source.StatusSignIn,
			InSearch: false, Local: false,
		},
	}
}

// serviceName names a scrobbling service as the boards do.
//
// Parameters:
//   - service: the service.
//
// Returns:
//   - string: its name.
func serviceName(service string) string {
	switch service {
	case scrobble.Lastfm:
		return "Last.fm"
	case scrobble.ListenBrainz:
		return "ListenBrainz"
	default:
		return service
	}
}

// statusLabel labels the Desktop section's Status row.
const statusLabel = "Status"

// labelOf returns the first line with a label, and panics when there is none.
//
// Parameters:
//   - lines: the lines.
//   - label: the label.
//
// Returns:
//   - pane.Line: the line.
func labelOf(lines []pane.Line, label string) pane.Line {
	for _, line := range lines {
		if line.Label == label {
			return line
		}
	}

	panic("no line labeled " + label)
}

// TestDesktopLinesPerPlatform covers the Desktop section on the other systems.
//
// macOS has the notifications, what q does, and the reopen, which the cursor moves between and
// clicks reach. A cursor kept from Linux's longer list is clamped to them. Windows has only the
// notifications and takes every key. Neither reads the desktop or the terminals.
func TestDesktopLinesPerPlatform(t *testing.T) {
	t.Parallel()

	mac := settingsBoardState(t, "settings-desktop-120x36", func(deps *Deps) {
		deps.Platform = platform.Features{Integrations: false, Attach: true}
	})
	mac.stops[sectionDesktop] = 5

	assert.Equal(t, []string{"Track changes", "Close with q", "Reopen where you left off"},
		settingstest.Labels(mac.lines()))

	mac.lines()
	assert.Equal(t, 2, mac.stop(), "the cursor clamps to the last row")

	mac.Key(keymap.Up, "")
	assert.Equal(t, 1, mac.stop())

	_, ok := mac.Click(pane.PillZone{Stop: 2, Pill: 1})
	require.True(t, ok)
	assert.Equal(t, 2, mac.stop())

	windows := settingsBoardState(t, "settings-desktop-120x36", func(deps *Deps) {
		deps.Platform = platform.Features{Integrations: false, Attach: false}
	})
	windows.section = sectionPlayback

	assert.Nil(t, windows.enterSection(sectionDesktop), "nothing to read on Windows")

	assert.Equal(t, []string{"Track changes"}, settingstest.Labels(windows.lines()))

	for _, key := range []string{keymap.Down, keymap.Up, keymap.Left, keymap.Right, keymap.Enter, "x"} {
		assert.NotPanics(t, func() { windows.Key(key, "") }, key)
	}

	_, ok = windows.Click(pane.LineZone{Stop: 0})
	assert.True(t, ok)
}

// TestSourcesLines covers the Sources section.
//
// The button requests the Sources view from the caller. Each source shows its kind and its status
// as its card shows it. The local files' scan is among them, and each shows whether it is in
// search. A flip changes it through the Sources view's admin.
func TestSourcesLines(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-sources-120x36")
	view := rig.view
	lines := rig.state.lines()

	assert.Equal(t, []string{"Sources", localName, "Jellyfin", boardServerName, "Plex"}, settingstest.Labels(lines))
	assert.Equal(t, pane.ActionMsg{Act: pane.ActionOpenSources}, lines[0].Act.Press(0)())

	plex := lines[9]
	assert.Equal(t, []pane.Cell{
		{Text: "Plex", At: 15, Tone: theme.TextDim},
		{Text: "▲ not linked", At: 27, Tone: theme.Warning},
	}, plex.Cells)
	assert.Equal(t, "not in search", plex.Value.Text)

	view.Scan(true, 40)
	assert.Equal(t, "● scanning 40%", rig.state.lines()[6].Cells[1].Text)

	msgs := designtest.RunCmds(lines[6].Act.Press(0))
	require.Len(t, msgs, 1)
	assert.Equal(t, panelview.SourceSearchMsg{Err: nil, Key: source.LocalKey, On: false}, msgs[0])
}

// TestSourcesLinesWithoutView covers a view that has no Sources view to read, for which the section
// lists no source.
func TestSourcesLinesWithoutView(t *testing.T) {
	t.Parallel()

	state := settingsBoardState(t, "settings-sources-120x36", func(deps *Deps) { deps.Sources = nil })

	assert.Equal(t, []string{"Sources"}, settingstest.Labels(state.lines()))
}

// TestScrobbleReportClicks covers radio-browser.info's toggle under the cursor, where right writes
// Off through the settings writer at once, and enter writes On again.
func TestScrobbleReportClicks(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-scrobbling-120x36")
	rig.press(t, "down", "down", "down")
	require.Equal(t, 5, rig.state.stop(), "the cursor is on radio-browser.info")

	rig.press(t, "right")
	assert.False(t, rig.state.values.On(settings.ReportClicksKey))

	rig.press(t, "enter")
	assert.True(t, rig.state.values.On(settings.ReportClicksKey))
	assert.Equal(t, []string{
		settings.ReportClicksKey + "=" + settings.TextFalse, settings.ReportClicksKey + "=" + settings.TextTrue,
	}, rig.store.Writes())
}
