// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package autostart

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// errBus is the failure of the fake unit.
var errBus = errors.New("bus gone")

// fakeUnit plays gofi's systemd unit: installed or not, enabled or not, and failing as set.
type fakeUnit struct {
	// checkErr fails Installed and Enabled, or is nil.
	checkErr error
	// changeErr fails Enable and Disable, or is nil.
	changeErr error
	// calls are the changes asked for.
	calls []string
	// mu guards every field.
	mu sync.Mutex
	// installed reports whether the unit is installed.
	installed bool
	// enabled reports whether the unit is enabled.
	enabled bool
}

// Installed reports what the fake is set to.
func (u *fakeUnit) Installed(context.Context) (bool, error) {
	u.mu.Lock()
	defer u.mu.Unlock()

	return u.installed, u.checkErr
}

// Enabled reports what the fake is set to.
func (u *fakeUnit) Enabled(context.Context) (bool, error) {
	u.mu.Lock()
	defer u.mu.Unlock()

	return u.enabled, u.checkErr
}

// Enable records the call and enables the unit, unless it fails.
func (u *fakeUnit) Enable(context.Context) error {
	return u.change("enable", true)
}

// Disable records the call and disables the unit, unless it fails.
func (u *fakeUnit) Disable(context.Context) error {
	return u.change("disable", false)
}

// change records a call and sets enabled, unless changeErr fails it.
func (u *fakeUnit) change(call string, on bool) error {
	u.mu.Lock()
	defer u.mu.Unlock()

	u.calls = append(u.calls, call)

	if u.changeErr != nil {
		return u.changeErr
	}

	u.enabled = on

	return nil
}

// made returns the changes asked for.
func (u *fakeUnit) made() []string {
	u.mu.Lock()
	defer u.mu.Unlock()

	return append([]string(nil), u.calls...)
}

// newSettings returns gofi's settings over a fresh database, closed when the test ends.
func newSettings(t *testing.T) *settings.Settings {
	t.Helper()

	st, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, st.Close()) })

	return settings.New(st, settings.Builtin())
}

// watchUnit runs Watch over cfg and unit until the test ends.
func watchUnit(t *testing.T, cfg SettingReader, unit Unit, log *zerolog.Logger) {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())

	var wg sync.WaitGroup

	wg.Go(func() { Watch(ctx, cfg, unit, log) })

	t.Cleanup(func() {
		cancel()
		wg.Wait()
	})
}

// waitCalls waits until the unit was asked for want.
func waitCalls(t *testing.T, unit *fakeUnit, want ...string) {
	t.Helper()

	require.Eventually(t, func() bool { return assert.ObjectsAreEqual(want, unit.made()) },
		5*time.Second, 5*time.Millisecond, "the unit is asked for %v, not %v", want, unit.made())
}

// TestWatch covers the setting reaching the unit: off at startup disables a unit enabled by
// hand, on enables it, a change of another setting asks nothing, and a failed enable is tried
// again on the next change.
func TestWatch(t *testing.T) {
	t.Parallel()

	cfg := newSettings(t)
	unit := &fakeUnit{checkErr: nil, changeErr: nil, calls: nil, mu: sync.Mutex{}, installed: true, enabled: true}
	log := zerolog.Nop()

	watchUnit(t, cfg, unit, &log)
	waitCalls(t, unit, "disable")

	_, err := cfg.Set(t.Context(), settingKey, []string{"true"})
	require.NoError(t, err)
	waitCalls(t, unit, "disable", "enable")

	_, err = cfg.Set(t.Context(), "ui.mouse", []string{"false"})
	require.NoError(t, err)

	unit.mu.Lock()
	unit.changeErr = errBus
	unit.mu.Unlock()

	_, err = cfg.Set(t.Context(), settingKey, []string{"false"})
	require.NoError(t, err)
	waitCalls(t, unit, "disable", "enable", "disable")

	unit.mu.Lock()
	unit.changeErr = nil
	unit.mu.Unlock()

	_, err = cfg.Set(t.Context(), "ui.mouse", []string{"true"})
	require.NoError(t, err)
	waitCalls(t, unit, "disable", "enable", "disable", "disable")
}

// TestWatchLeavesAlone covers the units the watch leaves alone: one already as the setting
// says, one that is not installed, and one that cannot be asked about, which it logs.
func TestWatchLeavesAlone(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	log := zerolog.New(&out)

	for _, unit := range []*fakeUnit{
		{checkErr: nil, changeErr: nil, calls: nil, mu: sync.Mutex{}, installed: true, enabled: false},
		{checkErr: nil, changeErr: nil, calls: nil, mu: sync.Mutex{}, installed: false, enabled: true},
		{checkErr: errBus, changeErr: nil, calls: nil, mu: sync.Mutex{}, installed: true, enabled: true},
	} {
		w := watcher{cfg: newSettings(t), unit: unit, log: &log, applied: false, have: false}
		w.apply(t.Context())
		assert.Empty(t, unit.made())
	}

	unreachable := &fakeUnit{checkErr: nil, changeErr: nil, calls: nil, mu: sync.Mutex{}, installed: true, enabled: true}
	w := watcher{cfg: newSettings(t), unit: unreachable, log: &log, applied: false, have: false}

	w.unit = &enabledFails{fakeUnit: unreachable}
	w.apply(t.Context())
	assert.Empty(t, unreachable.made())
	assert.Contains(t, out.String(), "could not tell whether gofi starts at login")
}

// enabledFails is a unit whose Enabled fails while it reports being installed.
type enabledFails struct {
	*fakeUnit
}

// Enabled fails.
func (enabledFails) Enabled(context.Context) (bool, error) {
	return false, errBus
}

// TestWatchUnreadable covers a setting that cannot be read, which is logged, and the watch
// ending when the settings' changes end.
func TestWatchUnreadable(t *testing.T) {
	t.Parallel()

	st, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	cfg := settings.New(st, settings.Builtin())
	require.NoError(t, st.Close())

	var out bytes.Buffer

	log := zerolog.New(&out)
	unit := &fakeUnit{checkErr: nil, changeErr: nil, calls: nil, mu: sync.Mutex{}, installed: true, enabled: true}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	Watch(ctx, cfg, unit, &log)
	assert.Contains(t, out.String(), "could not read whether gofi starts at login")
	assert.Empty(t, unit.made())
}
