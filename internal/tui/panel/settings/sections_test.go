// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"errors"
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
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/desktop/platform"
	"github.com/nicholas-fedor/gofi/internal/doctor"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	settingstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	sourcesview "github.com/nicholas-fedor/gofi/internal/tui/panel/sources"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// listLineup is a lineup that holds the sources in memory and counts nothing. It takes in a change
// of a source's search, which the Sources section makes through the Sources view.
type listLineup struct {
	// list holds the sources, in display order.
	list []sourcecard.Source
}

// fakeReports holds a scrobbler's latest report.
type fakeReports struct {
	// report is the latest report.
	report scrobble.Report
}

// The fakes stand in for the lineup and the scrobbler.
var (
	_ sourcesview.Lineup = (*listLineup)(nil)
	_ Reporter           = (*fakeReports)(nil)
)

// Report returns the latest report.
func (f *fakeReports) Report() scrobble.Report {
	return f.report
}

// Add adds nothing, since the sections add no source.
func (*listLineup) Add(*source.Connection) {}

// Albums counts nothing.
func (*listLineup) Albums(string) (int, bool) { return 0, false }

// Connection finds no source, since the sections list no connection.
func (*listLineup) Connection(string) (source.Connection, bool) { return source.Connection{}, false }

// Drop removes nothing.
func (*listLineup) Drop(string) bool { return false }

// MarkInSearch records whether a search of every source asks the source with key.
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
func (*listLineup) Playlists(string) (int, bool) { return 0, false }

// Replace replaces nothing and reports no active source.
func (*listLineup) Replace(*source.Connection) bool { return false }

// Sources returns the sources, in display order.
func (l *listLineup) Sources() []sourcecard.Source { return slices.Clone(l.list) }

// Tallied counts nothing.
func (*listLineup) Tallied(string, int) {}

// settingsBoardState returns the Settings view a settings section board shows. The view opens on
// the board's section with its controls in focus and the cursor on the board's row. It holds the
// board's settings, links and desktop check. It holds what the rest of the TUI keeps as the boards
// show it, such as the sources of the Sources board.
func settingsBoardState(t *testing.T, board string) *State {
	t.Helper()

	state := newBoardRig(t).state
	state.Resize(layout.Rect{Col: 0, Row: 0, Width: settingsPanelWidth, Height: settingsPanelHeight})
	boardLive(t, state)

	sections := map[string]struct {
		section Section
		stop    int
	}{
		"playback": {SectionPlayback, 1}, "library": {SectionLibrary, 2}, "sources": {SectionSources, 4},
		"scrobbling": {SectionScrobbling, 2}, "desktop": {SectionDesktop, 0},
		"advanced": {SectionAdvanced, 0},
	}

	name := strings.TrimPrefix(strings.SplitN(board, "-120x36", 2)[0], "settings-")
	at, ok := sections[name]
	require.True(t, ok, "board %s", board)

	state.section, state.listFocus = at.section, false
	state.stops[at.section] = at.stop

	state.landValues(&ReadMsg{Err: nil, values: settingstest.Values()})
	state.links = settingstest.BoardLinks()

	if board == "settings-scrobbling-120x36-link-listenbrainz" {
		state.links[0] = scrobble.Status{Service: scrobble.ListenBrainz, User: "", Queued: 0, Linked: false}
		state.stops[SectionScrobbling] = 0
	}

	state.desktop = desktopCheck{
		check: doctor.Check{Err: nil, Name: "desktop", Detail: settingstest.BoardDesktop, Warn: ""},
		asked: true, done: true,
	}

	state.deps.Terminals = settingstest.BoardTerminals{}
	state.terminals.asked = false
	state.Update(state.loadTerminals()())

	return state
}

// boardLive gives a view what the settings section boards show that the rest of the TUI keeps.
// The sources are those of the Sources board, with Jellyfin not checked yet. The music folders
// are kept current as the Library board says. The scrobbler has reported nothing, and the output
// is a device that names no backend. gofi's directories are under the home directory, and the log
// level is info.
//
// Returns:
//   - *sourcesview.State: the Sources view the view reads.
func boardLive(t *testing.T, state *State) *sourcesview.State {
	t.Helper()

	log := zerolog.Nop()
	lineup := &listLineup{list: boardSources()}
	admin := accountstest.NewSourceAdmin()
	view := sourcesview.New(&panelview.Runtime{Ctx: t.Context(), Run: designtest.Run(t)}, sourcesview.Deps{
		Lineup: lineup, Accounts: admin, Backend: admin, Folders: admin, Log: &log, Kinds: nil,
	})
	view.Watch(&source.WatchStatus{
		Folders: []source.WatchedFolder{
			{Root: filepath.Join(xdg.Home, "Music"), State: source.FolderWatched},
			{Root: settingstest.BoardNASFolder, State: source.FolderPolled},
		},
		PollEvery: 15 * time.Minute, Watching: false, Missing: false,
	})

	state.deps.Sources = view
	state.deps.Scrobble = &fakeReports{report: scrobble.Report{Stream: "", Services: nil, Entry: 0}}
	state.deps.Output, state.deps.Dirs, state.deps.LogLevel = settingstest.BoardOutput(), settingstest.BoardDirs(),
		settingstest.BoardLogLevel

	return view
}

// boardSources returns the sources the Sources board lists, as the Settings view's Sources
// section shows them. The local files and Navidrome are connected and in search. Jellyfin is in
// search and not checked yet. Plex is out of search with its credentials missing.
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

// labels returns the labels of the lines the cursor stops on, top down.
func labels(lines []paneLine) []string {
	out := make([]string, 0, len(lines))
	for _, at := range paneStops(lines) {
		out = append(out, lines[at].label)
	}

	return out
}

// TestPlaybackLines covers the Playback section. The sample rate's stepper goes over the rates
// the setting offers. The output shows as the Now playing view names it, and is left out for a
// device not known. ReplayGain's mode, steppers and clip limit follow, with the gains' ranges
// from their settings.
func TestPlaybackLines(t *testing.T) {
	t.Parallel()

	state := settingsBoardState(t, "settings-playback-120x36")
	lines := state.playbackLines()

	assert.Equal(t, []string{sampleRateCopy, caption.GainLabel, preampCopy, clipCopy, fallbackGainCopy}, labels(lines))
	assert.Equal(t, "Auto", lines[2].value.text)
	assert.Equal(t, valuePicker, lines[2].value.kind)
	assert.Equal(t, len("Auto")+pickerPad, lines[2].value.width)
	assert.Equal(t, menuAct(settings.SampleRateKey), lines[2].act)
	assert.Equal(t, "44.1 kHz · float32", lines[5].value.text)

	state.setOutput(output.Device{Backend: "PipeWire", Format: "float32", SampleRate: 192_000})
	assert.Equal(t, "PipeWire · 192 kHz · float32", state.playbackLines()[5].value.text, "the rate in use now")
	assert.Equal(t, 2, lines[10].value.chosen, "album")
	assert.Equal(t, "−6.0 dB", lines[19].value.text)
	assert.Equal(t, "For tracks without ReplayGain data, from −15 to +15 dB.", lines[20].label)

	state.deps.Output = output.Device{Backend: "", Format: "", SampleRate: 0}
	assert.Equal(t, valueNone, state.playbackLines()[5].value.kind, "no device names no output")
}

// TestDesktopLines covers the Desktop section's rows and its Status row. The Status row shows
// nothing before the check runs and checking while it runs. Once the check ran, the row shows
// its detail, warning or failure.
func TestDesktopLines(t *testing.T) {
	t.Parallel()

	state := settingsBoardState(t, "settings-desktop-120x36")
	assert.Equal(t, []string{trackChangesCopy, trayCopy, autostartCopy, closeWithQCopy, resumeCopy, terminalCopy},
		labels(state.desktopLines()))

	// tests lists desktop checks and the value the Desktop row shows.
	tests := []struct {
		name  string
		check desktopCheck
		want  paneValue
	}{
		{"not asked", desktopCheck{check: doctor.Check{}, asked: false, done: false}, noValue()},
		{
			"running",
			desktopCheck{check: doctor.Check{}, asked: true, done: false},
			textValue(style.GlyphLoading, theme.Accent, sourcecard.CheckingCopy, theme.TextMuted),
		},
		{
			"warning",
			desktopCheck{check: doctor.Check{Warn: "no service"}, asked: true, done: true},
			textValue(style.GlyphSignIn, theme.Warning, "no service", theme.TextMuted),
		},
		{
			"failed",
			desktopCheck{check: doctor.Check{Err: errors.New("broken")}, asked: true, done: true},
			textValue(style.GlyphFailed, theme.Error, "broken", theme.TextMuted),
		},
		{
			"passed",
			desktopCheck{check: doctor.Check{Detail: "fine"}, asked: true, done: true},
			textValue(style.GlyphDone, theme.Success, "fine", theme.TextMuted),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			state := settingsBoardState(t, "settings-desktop-120x36")
			state.desktop = tt.check

			assert.Equal(t, tt.want, state.desktopValue())
		})
	}
}

// TestCheckDesktop covers the desktop check running once, and not at all with nothing to check
// with.
func TestCheckDesktop(t *testing.T) {
	t.Parallel()

	state := settingsBoardState(t, "settings-desktop-120x36")
	state.desktop = desktopCheck{check: doctor.Check{}, asked: false, done: false}
	assert.Nil(t, state.checkDesktop(), "no probe checks nothing")
	assert.False(t, state.desktop.asked)

	state.deps.Probe = func(ctx context.Context) (string, error) { return "", errors.New("no bus") }

	checked, ok := state.checkDesktop()().(DesktopMsg)
	require.True(t, ok)
	assert.NotEmpty(t, checked.check.Warn)
	assert.Nil(t, state.checkDesktop(), "the check runs once")
}

// TestAdvancedLines covers the Advanced section: the mouse, how covers draw, the welcome's
// button, where credentials are kept, the directories from the home directory and the log level.
// The welcome's button turns the first run back on and asks for it again.
func TestAdvancedLines(t *testing.T) {
	t.Parallel()

	state := settingsBoardState(t, "settings-advanced-120x36")
	lines := state.advancedLines()

	assert.Equal(t, []string{mouseCopy, coverArtCopy, caption.FirstRunLabel}, labels(lines))
	assert.Equal(t, []string{"Auto", "Kitty", "Sixel", "Blocks"}, lines[5].value.pills)
	assert.Equal(t, settings.CoverArtKey, lines[5].act.key)
	assert.Equal(t, []string{"auto", "kitty", "sixel", "blocks"}, lines[5].act.choices)
	assert.Equal(t, sourcecard.BackendName(secrets.BackendKeyring), lines[8].value.text)
	assert.Equal(t, "~/.config/gofi", lines[17].value.text)
	assert.Equal(t, "info", lines[21].value.text)
	asked := lines[11].act.press(0)
	require.NotNil(t, asked)

	assert.Equal(t, ask.WelcomeMsg{}, asked(), "a view without a store writes nothing")
	assert.Equal(t, "true", state.values[settings.FirstRunKey].Text)

	file := state.values[settings.SecretsBackendKey]
	file.Text = secrets.BackendFile
	state.values[settings.SecretsBackendKey] = file
	assert.Equal(t, sourcecard.BackendName(secrets.BackendFile), state.advancedLines()[8].value.text)
}

// TestSigned covers the ends of a range: below zero with the minus sign, above it with a plus,
// and zero bare.
func TestSigned(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "−15", signed(-15))
	assert.Equal(t, "+15", signed(15))
	assert.Equal(t, "0", signed(0))
	assert.Equal(t, "+2", signed(1.6), "a whole number")
}

// TestDesktopLinesPerPlatform covers the Desktop section on the other systems. macOS keeps what q
// does and the reopen. The cursor moves between them and clicks reach them. A cursor kept from
// Linux's longer list is clamped to them. Windows reads that it has none and takes every key
// without a row to act on. It reads neither the desktop nor the terminals.
func TestDesktopLinesPerPlatform(t *testing.T) {
	t.Parallel()

	mac := settingsBoardState(t, "settings-desktop-120x36")
	mac.deps.Platform = platform.Features{Integrations: false, Attach: true}
	mac.stops[SectionDesktop] = 5

	assert.Equal(t, []string{closeWithQCopy, resumeCopy}, labels(mac.desktopLines()))

	mac.lines()
	assert.Equal(t, 1, mac.stop(), "the cursor clamps to the last row")

	mac.Key(keymap.Up, "")
	assert.Equal(t, 0, mac.stop())

	_, ok := mac.Click(PillZone{Stop: 1, Pill: 1})
	require.True(t, ok)
	assert.Equal(t, 1, mac.stop())

	windows := settingsBoardState(t, "settings-desktop-120x36")
	windows.deps.Platform = platform.Features{Integrations: false, Attach: false}
	windows.section = SectionPlayback

	assert.Nil(t, windows.OpenSection(SectionDesktop), "nothing to read on Windows")

	lines := windows.desktopLines()
	require.Empty(t, paneStops(lines))
	assert.Equal(t, noDesktopCopy, lines[len(lines)-1].label)

	for _, key := range []string{keymap.Down, keymap.Up, keymap.Left, keymap.Right, keymap.Enter, "x"} {
		assert.NotPanics(t, func() { windows.Key(key, "") }, key)
	}

	_, ok = windows.Click(LineZone{Stop: 0})
	assert.True(t, ok)
}

// TestSourcesLines covers the Sources section. The button asks the caller for the Sources view.
// Each source shows its kind and its status as its card shows it, the local files' scan among
// them. Each also shows whether it is in search, which a flip changes through the Sources view's
// admin.
func TestSourcesLines(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-sources-120x36")
	view := boardLive(t, rig.state)
	lines := rig.state.sourcesLines()

	assert.Equal(t, []string{"Sources", localName, "Jellyfin", boardServerName, "Plex"}, labels(lines))
	assert.Equal(t, ActionMsg{Act: ActionOpenSources}, lines[0].act.press(0)())

	plex := lines[9]
	assert.Equal(t, []paneCell{
		{text: "Plex", at: sourceKindInset, tone: theme.TextDim},
		{text: "▲ not linked", at: sourceStatusInset, tone: theme.Warning},
	}, plex.cells)
	assert.Equal(t, "not in search", plex.value.text)

	view.Scan(true, 40)
	assert.Equal(t, "● scanning 40%", rig.state.sourcesLines()[6].cells[1].text)

	msgs := runCmds(lines[6].act.press(0))
	require.Len(t, msgs, 1)
	assert.Equal(t, panelview.SourceSearchMsg{Err: nil, Key: source.LocalKey, On: false}, msgs[0])
}

// TestSourcesLinesWithoutView covers a view that has no Sources view to read: the section lists
// no source.
func TestSourcesLinesWithoutView(t *testing.T) {
	t.Parallel()

	state := settingsBoardState(t, "settings-sources-120x36")
	state.deps.Sources = nil

	assert.Equal(t, []string{"Sources"}, labels(state.sourcesLines()))
}
