// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !linux

package mpris

import (
	"context"

	"github.com/rs/zerolog"
)

// Run returns at once, because MPRIS is a Linux desktop interface.
//
// Parameters:
//   - _: the context, unused.
//   - _: the controller, unused.
//   - _: the cover finder, unused.
//   - _: the app, unused.
//   - _: the logger, unused.
//
// Returns:
//   - error: always nil.
func Run(context.Context, Controller, ArtFinder, App, *zerolog.Logger) error {
	return nil
}
