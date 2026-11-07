// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/adrg/xdg"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/desktop/terminal"
	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// SettingsStore is a settings store that keeps nothing: it records each write and answers with
// the value the built-in settings parse it to, or with Err.
type SettingsStore struct {
	// Err fails every write when set.
	Err error
	// writes records each write, as key=value with the values joined by commas.
	writes []string
	// mu guards writes.
	mu sync.Mutex
}

// SettingsLister lists the settings it holds, or fails with Err.
type SettingsLister struct {
	// Err fails every read when set.
	Err error
	// Values are what List returns.
	Values []settings.Value
}

// ScrobbleLinks reports the links it holds, or fails with Err.
type ScrobbleLinks struct {
	// Err fails every read when set.
	Err error
	// UnlinkErr fails every unlink when set.
	UnlinkErr error
	// Statuses are what ScrobbleStatuses returns.
	Statuses []scrobble.Status
	// Unlinked records the services unlinked, in order.
	Unlinked []string
}

// BoardTerminals finds the terminals the Desktop section's boards show: Konsole as the system
// default, and Alacritty, Ghostty, kitty, Konsole and WezTerm installed.
type BoardTerminals struct{}

// Sample data of the settings section boards.
const (
	// BoardNASFolder is the music folder on a network share the Library board lists.
	BoardNASFolder = "/mnt/nas/music"
	// BoardNotifier is the notification service the Notifications board's desktop check finds.
	BoardNotifier = "dunst 1.12.2"
	// BoardDesktop is what the desktop check reports on the Notifications board.
	BoardDesktop = "session bus, notifications by " + BoardNotifier
	// BoardLogLevel is the log level the Advanced board shows.
	BoardLogLevel = "info"
	// SettingsBoard is the plain-text frame of the Settings › Appearance board.
	SettingsBoard = "settings-appearance-120x36.txt"
	// boardSampleRate is the sample rate of the Playback board's output, in Hz.
	boardSampleRate = 44100
	// settingsCol is the frame column of the settings boards' main panel's left border.
	settingsCol = 24
	// settingsTop is the frame row of the settings boards' main panel's top border.
	settingsTop = 1
	// settingsWidth is the width of the settings boards' main panel, border included.
	settingsWidth = 96
	// settingsHeight is the height of the settings boards' main panel, border included.
	settingsHeight = 29
)

// NewSettingsStore returns a store that has recorded no write and fails none.
//
// Returns:
//   - *SettingsStore: the store.
func NewSettingsStore() *SettingsStore {
	return &SettingsStore{Err: nil, writes: nil, mu: sync.Mutex{}}
}

// SettingsValues returns every built-in setting as the settings section boards show it. Each is
// at its default, but for the album ReplayGain, the fallback gain of -6 dB and the music folders
// ~/Music and [BoardNASFolder].
//
// Returns:
//   - []settings.Value: the settings, in registry order.
func SettingsValues() []settings.Value {
	changed := map[string]string{
		"audio.replaygain": "album", "audio.replaygain_fallback": "-6",
		"local.paths": `["` + filepath.Join(xdg.Home, "Music") + `","` + BoardNASFolder + `"]`,
	}

	defs := settings.Builtin().Defs()
	values := make([]settings.Value, 0, len(defs))

	for _, def := range defs {
		value := settings.Value{Text: def.Default, Def: def, Default: true}
		if text, ok := changed[def.Key]; ok {
			value.Text, value.Default = text, false
		}

		values = append(values, value)
	}

	return values
}

// SettingsThemes returns the themes the settings boards list, in their order: nine of the
// built-in themes, with the Terminal theme third.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - []*theme.Theme: the themes.
func SettingsThemes(t *testing.T) []*theme.Theme {
	t.Helper()

	byID := map[string]*theme.Theme{}
	for _, each := range BuiltinThemes(t) {
		byID[each.ID] = each
	}

	ids := []string{
		"gofi-dark", "gofi-light", theme.TerminalID, "catppuccin-mocha", "catppuccin-latte", "tokyo-night",
		"gruvbox-dark", "nord", "dracula",
	}
	themes := make([]*theme.Theme, 0, len(ids))

	for _, id := range ids {
		require.Contains(t, byID, id)

		themes = append(themes, byID[id])
	}

	return themes
}

// SettingsPanel returns where the settings boards' main panel is in their frames, border
// included.
//
// Returns:
//   - layout.Rect: the panel.
func SettingsPanel() layout.Rect {
	return layout.Rect{Col: settingsCol, Row: settingsTop, Width: settingsWidth, Height: settingsHeight}
}

// BoardLinks returns how the Scrobbling board's services are linked: ListenBrainz as
// [BoardUser], and Last.fm not at all.
//
// Returns:
//   - []scrobble.Status: the links.
func BoardLinks() []scrobble.Status {
	return []scrobble.Status{
		{
			Setting: settings.ListenBrainz, Service: scrobble.ListenBrainz, User: BoardUser, Queued: 0, Linked: true,
			Refused: false,
		},
		{Setting: settings.Lastfm, Service: scrobble.Lastfm, User: "", Queued: 0, Linked: false, Refused: false},
	}
}

// BoardDirs returns gofi's directories as the Advanced board shows them, under the home
// directory.
//
// Returns:
//   - dirs.Dirs: the directories.
func BoardDirs() dirs.Dirs {
	return dirs.Dirs{
		Data: filepath.Join(xdg.Home, ".local", "share", "gofi"), Config: filepath.Join(xdg.Home, ".config", "gofi"),
		Cache: filepath.Join(xdg.Home, ".cache", "gofi"), State: filepath.Join(xdg.Home, ".local", "state", "gofi"),
		Runtime: "", Temp: "",
	}
}

// BoardOutput returns the output the Playback board shows: a device that names no backend.
//
// Returns:
//   - output.Device: the output.
func BoardOutput() output.Device {
	return output.Device{Backend: "", Format: "float32", SampleRate: boardSampleRate}
}

// BoardProbe checks the desktop as the Notifications board shows it: the session bus answers,
// and [BoardNotifier] shows the notifications.
//
// Returns:
//   - string: [BoardNotifier].
//   - error: nil.
func BoardProbe(context.Context) (string, error) {
	return BoardNotifier, nil
}

// List returns Values, or Err.
//
// Returns:
//   - []settings.Value: Values.
//   - error: Err.
func (f *SettingsLister) List(context.Context) ([]settings.Value, error) {
	return f.Values, f.Err
}

// ScrobbleStatuses returns Statuses, or Err.
//
// Returns:
//   - []scrobble.Status: Statuses.
//   - error: Err.
func (f *ScrobbleLinks) ScrobbleStatuses(context.Context) ([]scrobble.Status, error) {
	return f.Statuses, f.Err
}

// UnlinkScrobble records the service, or returns UnlinkErr.
//
// Parameters:
//   - _: unused.
//   - service: the service.
//
// Returns:
//   - error: UnlinkErr.
func (f *ScrobbleLinks) UnlinkScrobble(_ context.Context, service string) error {
	if f.UnlinkErr != nil {
		return f.UnlinkErr
	}

	f.Unlinked = append(f.Unlinked, service)

	return nil
}

// Set records the write and parses it as the built-in settings do.
//
// Parameters:
//   - key: the setting.
//   - args: the new value, as gofi config set takes it.
//
// Returns:
//   - settings.Value: the setting as the built-in settings parse it.
//   - error: Err, or why the built-in settings refuse the write.
func (p *SettingsStore) Set(_ context.Context, key string, args []string) (settings.Value, error) {
	p.mu.Lock()

	p.writes = append(p.writes, key+"="+strings.Join(args, ","))
	p.mu.Unlock()

	if p.Err != nil {
		return settings.Value{}, p.Err
	}

	def, err := settings.Builtin().Lookup(key)
	if err != nil {
		return settings.Value{}, err //nolint:wrapcheck // The fake answers as the settings do.
	}

	text, err := def.Parse(args)
	if err != nil {
		return settings.Value{}, err //nolint:wrapcheck // The fake answers as the settings do.
	}

	return settings.Value{Text: text, Def: def, Default: false}, nil
}

// Writes returns the writes made so far, as key=value with the values joined by commas.
//
// Returns:
//   - []string: the writes, in order.
func (p *SettingsStore) Writes() []string {
	p.mu.Lock()
	defer p.mu.Unlock()

	return append([]string(nil), p.writes...)
}

// Default returns Konsole.
//
// Returns:
//   - terminal.Entry: Konsole.
//   - error: nil.
func (BoardTerminals) Default() (terminal.Entry, error) {
	return boardTerminal("org.kde.konsole.desktop", "Konsole"), nil
}

// Terminals returns the five terminals, by name.
//
// Returns:
//   - []terminal.Entry: the terminals.
func (BoardTerminals) Terminals() []terminal.Entry {
	return []terminal.Entry{
		boardTerminal("Alacritty.desktop", "Alacritty"), boardTerminal("com.mitchellh.ghostty.desktop", "Ghostty"),
		boardTerminal("kitty.desktop", "kitty"), boardTerminal("org.kde.konsole.desktop", "Konsole"),
		boardTerminal("org.wezfurlong.wezterm.desktop", "WezTerm"),
	}
}

// boardTerminal returns a terminal of the boards.
//
// Parameters:
//   - id: its entry ID.
//   - name: its name.
//
// Returns:
//   - terminal.Entry: the terminal.
func boardTerminal(id, name string) terminal.Entry {
	return terminal.Entry{
		ID: id, Name: name, TryExec: "", Exec: []string{strings.ToLower(name)},
		Categories: []string{"TerminalEmulator"}, OnlyShowIn: nil, NotShowIn: nil, Hidden: false,
	}
}
