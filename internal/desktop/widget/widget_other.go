// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !linux

package widget

import (
	"context"

	"github.com/rs/zerolog"
)

// Run does nothing: the Plasma widget runs only on Linux desktops.
//
// Returns:
//   - error: nil.
func Run(context.Context, Controller, ArtFinder, App, *zerolog.Logger) error {
	return nil
}
