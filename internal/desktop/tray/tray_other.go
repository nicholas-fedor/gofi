// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !linux

package tray

import (
	"context"

	"github.com/rs/zerolog"
)

// Run returns at once, because the StatusNotifierItem tray is a Linux desktop interface.
//
// Parameters:
//   - _: the context, unused.
//   - _: the controller, unused.
//   - _: the app, unused.
//   - _: the settings, unused.
//   - _: the logger, unused.
//
// Returns:
//   - error: always nil.
func Run(context.Context, Controller, App, SettingReader, *zerolog.Logger) error {
	return nil
}
