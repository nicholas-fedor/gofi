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

// watcher applies the setting to the unit.
type watcher struct {
	// unit is gofi's unit.
	unit Unit
	// log receives what changed and the failures.
	log *zerolog.Logger
	// applied is the value applied last.
	applied bool
	// have reports whether any value was applied yet.
	have bool
}

// gofi's systemd user service is the unit.
var _ Unit = systemd.User{}

// Watch enables or disables unit as desktop.autostart says until ctx ends.
//
// It applies the setting at the start and after each change of it. At the start, the setting unset
// leaves the unit as it is, so a unit enabled with systemctl stays enabled until the setting goes
// on and off again.
//
// A unit that is not installed, or a system without systemd user services, is left alone. A failure
// is logged and the watch goes on, so the next change of the setting can still apply.
//
// Parameters:
//   - ctx: the lifetime of the watch.
//   - cfg: the settings.
//   - unit: gofi's unit.
//   - log: receives what changed and the failures.
func Watch(ctx context.Context, cfg settings.Watcher, unit Unit, log *zerolog.Logger) {
	watch := watcher{unit: unit, log: log, applied: false, have: false}

	for reading := range settings.Watch(ctx, cfg, settings.Autostart) {
		watch.apply(ctx, reading)
	}
}

// apply takes a reading of the setting.
//
// When it differs from the value applied last, apply enables or disables the unit to match it. A
// first read of the setting unset applies nothing, and a unit that is not installed is left alone.
// After a failure the value is not recorded as applied, and the next change of the setting tries
// again.
//
// Parameters:
//   - ctx: bounds the calls.
//   - reading: the setting's value.
func (w *watcher) apply(ctx context.Context, reading settings.Reading[bool]) {
	on, due := w.due(reading)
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

// due reports from a reading of the setting whether the unit should be brought in line with
// it. A first reading of the setting unset is recorded as applied and leaves the unit as
// systemctl left it.
//
// Parameters:
//   - reading: the setting's value.
//
// Returns:
//   - bool: whether the setting is on.
//   - bool: whether it differs from the value applied last.
//
//nolint:nonamedreturns // Same-type returns need names.
func (w *watcher) due(reading settings.Reading[bool]) (on, due bool) {
	if reading.Err != nil {
		w.log.Warn().Err(reading.Err).Msg("could not read whether gofi starts at login")

		return false, false
	}

	on = reading.Value

	switch {
	case w.have && on == w.applied:
		return on, false
	case !w.have && reading.Default:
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

// state reads whether the unit is installed and enabled.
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
