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

	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/desktop/platform"
	"github.com/nicholas-fedor/gofi/internal/doctor"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/local/watch"
	"github.com/nicholas-fedor/gofi/internal/ui/caption"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	welcomedialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/welcome"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// listLineup is a source set that holds the sources in memory, counts nothing and takes in a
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

// The fakes stand in for the source set and the scrobbler.
var (
	_ sourcesview.Lineup = (*listLineup)(nil)
	_ Reporter           = (*fakeReports)(nil)
)

// Albums counts nothing.
func (*listLineup) Albums(string) (int, bool) { return 0, false }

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

// Playlists counts nothing.
func (*listLineup) Playlists(string) (int, bool) { return 0, false }

// Report records nothing.
func (*listLineup) Report(string, error) {}

// Report returns the latest report.
func (f *fakeReports) Report() scrobble.Report {
	return f.report
}

// settingsBoardState returns the Settings view a settings section board shows: the board's
// section with its controls in focus and the cursor on the board's row, the board's settings,
// links and desktop check, and what the rest of the TUI keeps, as boardLive gives it.
func settingsBoardState(t *testing.T, board string) *State {
	t.Helper()

	state := newBoardRig(t).state
	state.Resize(settingsPanelHeight)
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

	state.landValues(&ReadMsg{Err: nil, values: designtest.SettingsValues()})
	state.links = designtest.BoardLinks()

	if board == "settings-scrobbling-120x36-link-listenbrainz" {
		state.links[0] = scrobble.Status{Service: scrobble.ListenBrainz, User: "", Queued: 0, Linked: false}
		state.stops[SectionScrobbling] = 0
	}

	state.desktop = desktopCheck{
		check: doctor.Check{Err: nil, Name: "desktop", Detail: designtest.BoardDesktop, Warn: ""},
		asked: true, done: true,
	}

	state.deps.Terminals = designtest.BoardTerminals{}
	state.terminals.asked = false
	state.Update(state.loadTerminals()())

	return state
}

// boardLive gives a view what the settings section boards show that the rest of the TUI keeps:
// the sources of the Sources board with Jellyfin not checked yet and the music folders kept
// current as the Library board says, a scrobbler that has reported nothing, the output of a
// device that names no backend, gofi's directories under the home directory, and the info log
// level.
//
// Returns:
//   - *sourcesview.State: the Sources view the view reads.
func boardLive(t *testing.T, state *State) *sourcesview.State {
	t.Helper()

	log := zerolog.Nop()
	lineup := &listLineup{list: boardSources()}
	view := sourcesview.New(sourcesview.Deps{
		Sources: func() []sourcecard.Source { return slices.Clone(lineup.list) }, Lineup: lineup,
		Admin: designtest.NewSourceAdmin(), Run: designtest.Run(t), Log: &log,
	})
	view.Watch(&watch.Status{
		Folders: []watch.Folder{
			{Root: filepath.Join(xdg.Home, "Music"), State: watch.FolderWatched},
			{Root: designtest.BoardNASFolder, State: watch.FolderPolled},
		},
		PollEvery: 15 * time.Minute, Watching: false, Missing: false,
	})

	state.deps.Sources = view
	state.deps.Scrobble = &fakeReports{report: scrobble.Report{Stream: "", Services: nil, Entry: 0}}
	state.deps.Output, state.deps.Dirs, state.deps.LogLevel = designtest.BoardOutput(), designtest.BoardDirs(),
		designtest.BoardLogLevel

	return view
}

// boardSources returns the sources the Sources board lists, as the Settings view's Sources
// section shows them: the local files and Navidrome connected and in search, Jellyfin in search
// and not checked yet, and Plex out of search with its credentials missing.
func boardSources() []sourcecard.Source {
	return []sourcecard.Source{
		{
			Searcher: nil, Err: nil, Key: source.LocalKey, Name: localName, Kind: source.LocalKey, Host: "",
			Status: source.StatusConnected, InSearch: true, Local: true,
		},
		{
			Searcher: nil, Err: nil, Key: designtest.JellyfinKey, Name: "Jellyfin", Kind: accounts.KindJellyfin,
			Host: "", Status: source.StatusUnchecked, InSearch: true, Local: false,
		},
		{
			Searcher: nil, Err: nil, Key: designtest.ServerKey, Name: boardServerName, Kind: accounts.KindSubsonic,
			Host: "", Status: source.StatusConnected, InSearch: true, Local: false,
		},
		{
			Searcher: nil, Err: fmt.Errorf("connect Plex: %w: %w", source.ErrSignIn, secrets.ErrNotFound),
			Key: designtest.PlexKey, Name: "Plex", Kind: accounts.KindPlex, Host: "", Status: source.StatusSignIn,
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

// TestPlaybackLines covers the Playback section: the sample rate's stepper over the rates the
// setting offers, the output the Now playing view names, left out for a device not known, and
// ReplayGain's mode, steppers and clip limit, with the gains' ranges from their settings.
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

	state.SetOutput(output.Device{Backend: "PipeWire", Format: "float32", SampleRate: 192_000})
	assert.Equal(t, "PipeWire · 192 kHz · float32", state.playbackLines()[5].value.text, "the rate in use now")
	assert.Equal(t, 2, lines[10].value.chosen, "album")
	assert.Equal(t, "−6.0 dB", lines[19].value.text)
	assert.Equal(t, "For tracks without ReplayGain data, from −15 to +15 dB.", lines[20].label)

	state.deps.Output = output.Device{Backend: "", Format: "", SampleRate: 0}
	assert.Equal(t, valueNone, state.playbackLines()[5].value.kind, "no device names no output")
}

// TestDesktopLines covers the Desktop section's rows and its Status row: nothing before the check
// runs, checking while it runs, and the check's detail, warning or failure once it ran.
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
// button, which asks the caller to show the first run again, where credentials are kept, the
// directories from the home directory and the log level.
func TestAdvancedLines(t *testing.T) {
	t.Parallel()

	state := settingsBoardState(t, "settings-advanced-120x36")
	lines := state.advancedLines()

	assert.Equal(t, []string{mouseCopy, coverArtCopy, welcomedialog.Crumb}, labels(lines))
	assert.Equal(t, []string{"Auto", "Kitty", "Sixel", "Blocks"}, lines[5].value.pills)
	assert.Equal(t, settings.CoverArtKey, lines[5].act.key)
	assert.Equal(t, []string{"auto", "kitty", "sixel", "blocks"}, lines[5].act.choices)
	assert.Equal(t, sourcecard.BackendName(secrets.BackendKeyring), lines[8].value.text)
	assert.Equal(t, "~/.config/gofi", lines[17].value.text)
	assert.Equal(t, "info", lines[21].value.text)
	assert.Equal(t, ActionMsg{Arg: "", Act: ActionWelcome}, lines[11].act.press(0)())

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

// TestDesktopLinesPerPlatform covers the Desktop section on the other systems: macOS keeps what q
// does and the reopen, which the cursor moves between and clicks reach, with a cursor kept from
// Linux's longer list clamped to them, and Windows reads that it has none, takes every key without
// a row to act on, and reads neither the desktop nor the terminals.
func TestDesktopLinesPerPlatform(t *testing.T) {
	t.Parallel()

	mac := settingsBoardState(t, "settings-desktop-120x36")
	mac.deps.Platform = platform.Features{Integrations: false, Attach: true}
	mac.stops[SectionDesktop] = 5

	assert.Equal(t, []string{closeWithQCopy, resumeCopy}, labels(mac.desktopLines()))

	mac.lines()
	assert.Equal(t, 1, mac.stop(), "the cursor clamps to the last row")

	mac.Key(keymap.Up)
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
		assert.NotPanics(t, func() { windows.Key(key) }, key)
	}

	_, ok = windows.Click(LineZone{Stop: 0})
	assert.True(t, ok)
}
