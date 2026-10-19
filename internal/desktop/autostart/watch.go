// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package autostart

import (
	"context"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/desktop/systemd"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// Unit is gofi's systemd user unit.
type Unit interface {
	// Installed reports whether the unit is installed.
	Installed(ctx context.Context) (bool, error)
	// Enabled reports whether the unit starts with the desktop session.
	Enabled(ctx context.Context) (bool, error)
	// Enable makes the unit start with the desktop session.
	Enable(ctx context.Context) error
	// Disable stops the unit starting with the desktop session.
	Disable(ctx context.Context) error
}

// SettingReader reads the setting and signals when settings change.
type SettingReader interface {
	// Get returns a setting's value, and whether it is the default.
	Get(ctx context.Context, key string) (settings.Value, error)
	// Changes returns a channel that receives a value after settings change, closed once ctx
	// ends.
	Changes(ctx context.Context) <-chan struct{}
}

// watcher applies the setting to the unit.
type watcher struct {
	// cfg holds the setting.
	cfg SettingReader
	// unit is gofi's unit.
	unit Unit
	// log receives what changed and the failures.
	log *zerolog.Logger
	// applied is the value applied last.
	applied bool
	// have reports whether any value was applied yet.
	have bool
}

// The setting the watch applies.
const (
	// settingKey is whether gofi starts in the background at login.
	settingKey = "desktop.autostart"
	// textOn is the setting's text when it is on.
	textOn = "true"
)

// gofi's systemd user service is the unit, and gofi's settings are what the watch reads.
var (
	_ Unit          = systemd.User{}
	_ SettingReader = (*settings.Settings)(nil)
)

// Watch enables or disables unit as desktop.autostart says, now and after each change of it,
// until ctx ends. At the start, the setting off leaves the unit as it is, so a unit enabled with
// systemctl stays enabled until the setting goes on and off again. A unit that is not installed, or a system
// without systemd user services, is left alone. A failure is logged and the watch goes on, so
// the next change can still apply.
//
// Parameters:
//   - ctx: the lifetime of the watch.
//   - cfg: the settings.
//   - unit: gofi's unit.
//   - log: receives what changed and the failures.
func Watch(ctx context.Context, cfg SettingReader, unit Unit, log *zerolog.Logger) {
	changes := cfg.Changes(ctx)
	watch := watcher{cfg: cfg, unit: unit, log: log, applied: false, have: false}

	for {
		watch.apply(ctx)

		select {
		case <-ctx.Done():
			return
		case _, ok := <-changes:
			if !ok {
				return
			}
		}
	}
}

// apply reads the setting and, when it differs from the value applied last, enables or disables
// the unit to match it. A first read of the setting off applies nothing, and a unit that is not
// installed is left alone. A failure leaves the value unapplied, so the next change tries again.
//
// Parameters:
//   - ctx: bounds the read and the calls.
func (w *watcher) apply(ctx context.Context) {
	on, due := w.due(ctx)
	if !due {
		return
	}

	enabled, installed, known := w.state(ctx)
	if !known {
		return
	}

	if installed && enabled != on {
		change := w.unit.Disable
		if on {
			change = w.unit.Enable
		}

		if !w.run(ctx, change) {
			return
		}
	}

	w.have, w.applied = true, on
}

// due reads the setting and reports whether the unit should be brought in line with it. A first
// read of the setting off, as it is unless set, is recorded as applied and leaves the unit as
// systemctl left it.
//
// Parameters:
//   - ctx: bounds the read.
//
// Returns:
//   - bool: whether the setting is on.
//   - bool: whether it differs from the value applied last.
//
//nolint:nonamedreturns // Same-type returns need names.
func (w *watcher) due(ctx context.Context) (on, due bool) {
	value, err := w.cfg.Get(ctx, settingKey)
	if err != nil {
		w.log.Warn().Err(err).Msg("could not read whether gofi starts at login")

		return false, false
	}

	on = value.Text == textOn

	switch {
	case w.have && on == w.applied:
		return on, false
	case !w.have && value.Default:
		w.have, w.applied = true, on

		return on, false
	default:
		return on, true
	}
}

// run enables or disables the unit with change, logging what happened.
//
// Parameters:
//   - ctx: bounds the call.
//   - change: the unit's Enable or Disable.
//
// Returns:
//   - bool: whether the change worked.
func (w *watcher) run(ctx context.Context, change func(ctx context.Context) error) bool {
	err := change(ctx)
	if err != nil {
		w.log.Warn().Err(err).Msg("could not change whether gofi starts at login")

		return false
	}

	w.log.Info().Msg("changed whether gofi starts at login")

	return true
}

// state asks whether the unit is installed and enabled.
//
// Parameters:
//   - ctx: bounds the calls.
//
// Returns:
//   - enabled: whether the unit starts with the desktop session.
//   - installed: whether the unit is installed, false too where systemd cannot be asked.
//   - known: whether the answer holds, false when an installed unit's state cannot be read.
//
//nolint:nonamedreturns // Same-type returns need names.
func (w *watcher) state(ctx context.Context) (enabled, installed, known bool) {
	installed, err := w.unit.Installed(ctx)
	if err != nil || !installed {
		w.log.Debug().Err(err).Msg("no gofi service to start at login")

		return false, false, true
	}

	enabled, err = w.unit.Enabled(ctx)
	if err != nil {
		w.log.Warn().Err(err).Msg("could not tell whether gofi starts at login")

		return false, true, false
	}

	return enabled, true, true
}
