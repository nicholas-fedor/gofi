// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package launcher

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// errBus is the failure of the fake starter.
var errBus = errors.New("bus gone")

// fakeStarter records the units it is asked to start, or fails.
type fakeStarter struct {
	// err fails each start, or is nil.
	err error
	// started are the command lines, one per unit.
	started [][]string
	// names are the units' names.
	names []string
}

// StartTransient records the unit, or fails.
func (f *fakeStarter) StartTransient(_ context.Context, name, _ string, argv []string) error {
	if f.err != nil {
		return f.err
	}

	f.names = append(f.names, name)
	f.started = append(f.started, argv)

	return nil
}

// newSettings returns gofi's settings over a fresh database with desktop.terminal set to
// terminal, or left as it is for "".
func newSettings(t *testing.T, terminal string) *settings.Settings {
	t.Helper()

	st, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, st.Close()) })

	cfg := settings.New(st, settings.Builtin())

	if terminal != "" {
		_, err = cfg.Set(t.Context(), terminalKey, []string{terminal})
		require.NoError(t, err)
	}

	return cfg
}

// program writes a runnable file name in dir and returns its path.
func program(t *testing.T, dir, name string) string {
	t.Helper()

	path := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\n"), 0o700))

	return path
}

// TestOpenTUI covers opening the terminal: by name on the search path with its words, by its
// own path, and in a unit named afresh each time.
func TestOpenTUI(t *testing.T) {
	t.Parallel()

	bin := t.TempDir()
	konsole := program(t, bin, "konsole")
	units := &fakeStarter{err: nil, started: nil, names: nil}

	l := New(newSettings(t, "konsole -e"), units, "/opt/gofi", "relative:"+bin, nil)
	require.NoError(t, l.OpenTUI(t.Context()))

	l = New(newSettings(t, konsole), units, "/opt/gofi", "", nil)
	require.NoError(t, l.OpenTUI(t.Context()))
	require.NoError(t, l.OpenTUI(t.Context()))

	assert.Equal(t, [][]string{
		{konsole, "-e", "/opt/gofi"}, {konsole, "/opt/gofi"}, {konsole, "/opt/gofi"},
	}, units.started)
	require.Len(t, units.names, 3)
	assert.NotEqual(t, units.names[1], units.names[2])
}

// TestOpenTUIFails covers the terminals that do not open: none named, one that is not found,
// one that is not runnable, and a start that fails.
func TestOpenTUIFails(t *testing.T) {
	t.Parallel()

	bin := t.TempDir()
	program(t, bin, "kitty")
	require.NoError(t, os.WriteFile(filepath.Join(bin, "notes"), nil, 0o600))

	units := &fakeStarter{err: nil, started: nil, names: nil}

	require.ErrorIs(t, New(newSettings(t, " "), units, "/opt/gofi", bin, nil).OpenTUI(t.Context()), ErrNoTerminal)
	require.ErrorIs(t, New(newSettings(t, "foot"), units, "/opt/gofi", bin, nil).OpenTUI(t.Context()), ErrNotFound)
	require.ErrorIs(t, New(newSettings(t, "notes"), units, "/opt/gofi", bin, nil).OpenTUI(t.Context()), ErrNotFound)
	require.ErrorIs(t, New(newSettings(t, bin+"/foot"), units, "/opt/gofi", "", nil).OpenTUI(t.Context()), ErrNotFound)

	failing := &fakeStarter{err: errBus, started: nil, names: nil}
	require.ErrorIs(t, New(newSettings(t, "kitty"), failing, "/opt/gofi", bin, nil).OpenTUI(t.Context()), errBus)

	cfg := newSettings(t, "")
	l := New(cfg, units, "/opt/gofi", bin, nil)
	assert.Empty(t, units.started)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	require.Error(t, l.OpenTUI(ctx), "a setting that cannot be read")
}

// TestRaiseQuit covers the media controls raising gofi serve, which opens the TUI, and quitting
// it, which stops it.
func TestRaiseQuit(t *testing.T) {
	t.Parallel()

	bin := t.TempDir()
	foot := program(t, bin, "foot")
	units := &fakeStarter{err: nil, started: nil, names: nil}
	stopped := false

	l := New(newSettings(t, "foot"), units, "/opt/gofi", bin, func() { stopped = true })
	require.NoError(t, l.Raise(t.Context()))
	assert.Equal(t, [][]string{{foot, "/opt/gofi"}}, units.started)

	l.Quit()
	assert.True(t, stopped)
	assert.NotEmpty(t, Self())
}
