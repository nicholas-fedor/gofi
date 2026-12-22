// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package autostart

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"slices"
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

// fakeUnit plays gofi's systemd unit, which is installed or not, enabled or not, and fails as set.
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
//
// Returns:
//   - bool: whether the unit is installed.
//   - error: the check failure, or nil.
func (u *fakeUnit) Installed(context.Context) (bool, error) {
	u.mu.Lock()
	defer u.mu.Unlock()

	return u.installed, u.checkErr
}

// Enabled reports what the fake is set to.
//
// Returns:
//   - bool: whether the unit is enabled.
//   - error: the check failure, or nil.
func (u *fakeUnit) Enabled(context.Context) (bool, error) {
	u.mu.Lock()
	defer u.mu.Unlock()

	return u.enabled, u.checkErr
}

// Enable records the call and enables the unit, unless it fails.
//
// Returns:
//   - error: the change failure, or nil.
func (u *fakeUnit) Enable(context.Context) error {
	return u.change("enable", true)
}

// Disable records the call and disables the unit, unless it fails.
//
// Returns:
//   - error: the change failure, or nil.
func (u *fakeUnit) Disable(context.Context) error {
	return u.change("disable", false)
}

// change records a call and sets enabled, unless changeErr fails it.
//
// Parameters:
//   - call: the change to record.
//   - on: whether the unit becomes enabled.
//
// Returns:
//   - error: the change failure, or nil.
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
//
// Returns:
//   - []string: a copy of the changes, in order.
func (u *fakeUnit) made() []string {
	u.mu.Lock()
	defer u.mu.Unlock()

	return append([]string(nil), u.calls...)
}

// newSettings returns gofi's settings over a fresh database, closed when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *settings.Settings: the settings.
func newSettings(t *testing.T) *settings.Settings {
	t.Helper()

	st, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, st.Close()) })

	return settings.New(st, settings.Builtin())
}

// watchUnit runs Watch over the settings and the unit until the test ends.
//
// Parameters:
//   - t: the test.
//   - cfg: the settings.
//   - unit: the unit.
//   - log: where failures are logged.
func watchUnit(t *testing.T, cfg settings.Watcher, unit Unit, log *zerolog.Logger) {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())

	var wg sync.WaitGroup

	wg.Go(func() { Watch(ctx, cfg, unit, log) })

	t.Cleanup(func() {
		cancel()
		wg.Wait()
	})
}

// waitUnit waits until the condition is true of the unit, failing the test after 5 seconds.
//
// Parameters:
//   - t: the test.
//   - unit: the unit.
//   - what: what the wait is for, shown when it fails.
//   - cond: the condition.
func waitUnit(t *testing.T, unit *fakeUnit, what string, cond func(u *fakeUnit) bool) {
	t.Helper()

	require.Eventually(t, func() bool {
		unit.mu.Lock()
		defer unit.mu.Unlock()

		return cond(unit)
	}, 5*time.Second, 5*time.Millisecond, what)
}

// TestWatch covers the unit following the setting. At startup, on enables a unit left disabled, and
// off disables it. A failed disable is tried again on the next change of the setting.
func TestWatch(t *testing.T) {
	t.Parallel()

	cfg := newSettings(t)
	unit := &fakeUnit{checkErr: nil, changeErr: nil, calls: nil, mu: sync.Mutex{}, installed: true, enabled: false}
	log := zerolog.Nop()

	_, err := cfg.Set(t.Context(), settings.AutostartKey, []string{"true"})
	require.NoError(t, err)

	watchUnit(t, cfg, unit, &log)
	waitUnit(t, unit, "the unit is enabled", func(u *fakeUnit) bool { return u.enabled })

	unit.mu.Lock()
	unit.changeErr = errBus
	unit.mu.Unlock()

	_, err = cfg.Set(t.Context(), settings.AutostartKey, []string{"false"})
	require.NoError(t, err)
	waitUnit(t, unit, "a disable is tried", func(u *fakeUnit) bool { return slices.Contains(u.calls, "disable") })

	unit.mu.Lock()
	unit.changeErr = nil
	unit.mu.Unlock()

	_, err = cfg.Set(t.Context(), settings.AutostartKey, []string{"false"})
	require.NoError(t, err)
	waitUnit(t, unit, "the unit is disabled", func(u *fakeUnit) bool { return !u.enabled })
	assert.Equal(t, "enable", unit.made()[0])
}

// TestWatchUnset covers a setting left off. At startup a unit enabled by hand is left enabled, and
// is disabled once the setting goes on and off again.
func TestWatchUnset(t *testing.T) {
	t.Parallel()

	cfg := newSettings(t)
	unit := &fakeUnit{checkErr: nil, changeErr: nil, calls: nil, mu: sync.Mutex{}, installed: true, enabled: true}
	log := zerolog.Nop()

	w := watcher{unit: unit, log: &log, applied: false, have: false}
	w.apply(t.Context(), heard(t, cfg))
	assert.Empty(t, unit.made())

	_, err := cfg.Set(t.Context(), settings.AutostartKey, []string{"true"})
	require.NoError(t, err)
	w.apply(t.Context(), heard(t, cfg))

	_, err = cfg.Set(t.Context(), settings.AutostartKey, []string{"false"})
	require.NoError(t, err)
	w.apply(t.Context(), heard(t, cfg))

	assert.Equal(t, []string{"disable"}, unit.made(), "the unit was enabled already when the setting went on")
}

// TestWatchLeavesAlone covers the units the watch leaves alone:
//   - one already as the setting says.
//   - one that is not installed.
//   - one that cannot be asked about, which is logged.
func TestWatchLeavesAlone(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	log := zerolog.New(&out)

	on := func() *settings.Settings {
		cfg := newSettings(t)

		_, err := cfg.Set(t.Context(), settings.AutostartKey, []string{"true"})
		require.NoError(t, err)

		return cfg
	}

	for _, unit := range []*fakeUnit{
		{checkErr: nil, changeErr: nil, calls: nil, mu: sync.Mutex{}, installed: true, enabled: true},
		{checkErr: nil, changeErr: nil, calls: nil, mu: sync.Mutex{}, installed: false, enabled: false},
		{checkErr: errBus, changeErr: nil, calls: nil, mu: sync.Mutex{}, installed: true, enabled: false},
	} {
		w := watcher{unit: unit, log: &log, applied: false, have: false}
		w.apply(t.Context(), heard(t, on()))
		assert.Empty(t, unit.made())
	}

	unreachable := &fakeUnit{checkErr: nil, changeErr: nil, calls: nil, mu: sync.Mutex{}, installed: true, enabled: false}
	w := watcher{unit: &enabledFails{fakeUnit: unreachable}, log: &log, applied: false, have: false}
	w.apply(t.Context(), heard(t, on()))
	assert.Empty(t, unreachable.made())
	assert.Contains(t, out.String(), "could not tell whether gofi starts at login")
}

// enabledFails is a unit whose Enabled fails while it reports being installed.
type enabledFails struct {
	*fakeUnit
}

// Enabled fails.
//
// Returns:
//   - bool: always false.
//   - error: always the failure.
func (enabledFails) Enabled(context.Context) (bool, error) {
	return false, errBus
}

// TestWatchUnreadable covers a setting that cannot be read, which is logged. It also covers the
// watch ending when the settings' changes end.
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

// heard reads the autostart setting once.
//
// Parameters:
//   - t: the test.
//   - cfg: the settings.
//
// Returns:
//   - settings.Reading[bool]: the setting and whether it is the default.
func heard(t *testing.T, cfg *settings.Settings) settings.Reading[bool] {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	return <-settings.Watch(ctx, cfg, settings.Autostart)
}
