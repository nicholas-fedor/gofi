// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package launcher

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/desktop/terminal"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Failures of the fakes.
var (
	// errBus is the failure of the fake starter.
	errBus = errors.New("bus gone")
	// errNoTerminal is the failure of the fake finder for a terminal or program it does not have.
	errNoTerminal = errors.New("terminal not found")
)

// fakeStarter records the units it is asked to start, or fails.
type fakeStarter struct {
	// err fails each start, or is nil.
	err error
	// started are the command lines, one per unit.
	started [][]string
	// names are the units' names.
	names []string
}

// fakeTerminals plays the finder, with Konsole the default, kitty installed, and the programs under
// /usr/bin.
type fakeTerminals struct {
	// none reports whether no terminal is installed.
	none bool
}

// StartTransient records the unit, or fails.
//
// Parameters:
//   - name: the unit's name.
//   - argv: the command and its arguments.
//
// Returns:
//   - error: the start failure, or nil.
func (f *fakeStarter) StartTransient(_ context.Context, name, _ string, argv []string) error {
	if f.err != nil {
		return f.err
	}

	f.names = append(f.names, name)
	f.started = append(f.started, argv)

	return nil
}

// Default returns Konsole, or fails with none installed.
//
// Returns:
//   - terminal.Entry: the terminal.
//   - error: that no terminal is installed.
func (f fakeTerminals) Default() (terminal.Entry, error) {
	if f.none {
		return terminal.Entry{}, errNoTerminal
	}

	return terminal.Entry{ID: "org.kde.konsole.desktop", Name: "Konsole", Exec: []string{"konsole"}}, nil
}

// Find returns kitty, or fails for any other ID.
//
// Parameters:
//   - id: the desktop entry's ID.
//
// Returns:
//   - terminal.Entry: the terminal.
//   - error: that no terminal has the ID.
func (fakeTerminals) Find(id string) (terminal.Entry, error) {
	if id != "kitty.desktop" {
		return terminal.Entry{}, errNoTerminal
	}

	return terminal.Entry{ID: id, Name: "kitty", Exec: []string{"kitty"}}, nil
}

// Command runs argv after the terminal's program, with its window named, failing for a terminal
// called broken.
//
// Parameters:
//   - entry: the terminal.
//   - appID: the window's app ID.
//   - title: the window's title.
//   - argv: the command to run and its arguments.
//
// Returns:
//   - []string: the full command.
//   - error: that the terminal is broken.
func (fakeTerminals) Command(entry *terminal.Entry, appID, title string, argv []string) ([]string, error) {
	if entry.Name == "broken" {
		return nil, errNoTerminal
	}

	return append([]string{"/usr/bin/" + entry.Exec[0], appID, title, "-e"}, argv...), nil
}

// Which finds the programs whose names start with k or f.
//
// Parameters:
//   - name: the program's name.
//
// Returns:
//   - string: the program's path.
//   - error: that the program is not installed.
func (fakeTerminals) Which(name string) (string, error) {
	if !strings.HasPrefix(name, "k") && !strings.HasPrefix(name, "f") {
		return "", errNoTerminal
	}

	return "/usr/bin/" + name, nil
}

// newSettings returns gofi's settings over a fresh database with desktop.terminal set to choice, or
// left at the default for "".
//
// Parameters:
//   - t: the test.
//   - choice: the terminal's ID, or empty for the default.
//
// Returns:
//   - *settings.Settings: the settings.
func newSettings(t *testing.T, choice string) *settings.Settings {
	t.Helper()

	st, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, st.Close()) })

	cfg := settings.New(st, settings.Builtin())

	if choice != "" {
		_, err = cfg.Set(t.Context(), settings.TerminalKey, []string{choice})
		require.NoError(t, err)
	}

	return cfg
}

// TestOpenTUI covers the terminals the TUI opens in, each in a unit named afresh:
//   - the user's default when desktop.terminal is empty.
//   - the terminal of an entry ID.
//   - a command with gofi after it.
func TestOpenTUI(t *testing.T) {
	t.Parallel()

	units := &fakeStarter{err: nil, started: nil, names: nil}

	for _, choice := range []string{"", "kitty.desktop", "foot --app-id gofi"} {
		l := New(newSettings(t, choice), units, fakeTerminals{none: false}, "/opt/gofi", nil)
		require.NoError(t, l.Raise(t.Context()), choice)
	}

	assert.Equal(t, [][]string{
		{"/usr/bin/konsole", "gofi", "gofi", "-e", "/opt/gofi"},
		{"/usr/bin/kitty", "gofi", "gofi", "-e", "/opt/gofi"},
		{"/usr/bin/foot", "--app-id", "gofi", "/opt/gofi"},
	}, units.started)

	again := &fakeStarter{err: nil, started: nil, names: nil}
	l := New(newSettings(t, ""), again, fakeTerminals{none: false}, "/opt/gofi", nil)
	require.NoError(t, l.Raise(t.Context()))
	require.NoError(t, l.Raise(t.Context()))
	require.Len(t, again.names, 2)
	assert.NotEqual(t, again.names[0], again.names[1], "each terminal has a unit of its own")
}

// TestOpenTUIFails covers the terminals that do not open:
//   - none installed.
//   - an entry not installed.
//   - a command whose program is not found.
//   - a start that fails.
func TestOpenTUIFails(t *testing.T) {
	t.Parallel()

	units := &fakeStarter{err: nil, started: nil, names: nil}

	open := func(choice string, terminals Terminals, starter Starter) error {
		return New(newSettings(t, choice), starter, terminals, "/opt/gofi", nil).Raise(t.Context())
	}

	require.ErrorIs(t, open("", fakeTerminals{none: true}, units), errNoTerminal)
	require.ErrorIs(t, open("alacritty.desktop", fakeTerminals{none: false}, units), errNoTerminal)
	require.ErrorIs(t, open("xterm -e", fakeTerminals{none: false}, units), errNoTerminal)
	require.ErrorIs(t, open("", fakeTerminals{none: false}, &fakeStarter{err: errBus, started: nil, names: nil}), errBus)
	assert.Empty(t, units.started)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	l := New(newSettings(t, ""), units, fakeTerminals{none: false}, "/opt/gofi", nil)
	require.Error(t, l.Raise(ctx), "a setting that cannot be read")
}

// TestRaiseQuit covers the media controls raising gofi serve, which opens the TUI, and quitting it,
// which stops it.
func TestRaiseQuit(t *testing.T) {
	t.Parallel()

	units := &fakeStarter{err: nil, started: nil, names: nil}
	stopped := false

	l := New(newSettings(t, ""), units, fakeTerminals{none: false}, "/opt/gofi", func() { stopped = true })
	require.NoError(t, l.Raise(t.Context()))
	assert.Len(t, units.started, 1)

	l.Quit()
	assert.True(t, stopped)
	assert.NotEmpty(t, Self())
}
