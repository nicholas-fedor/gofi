// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !linux

package tray

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// Run returns at once, because the StatusNotifierItem tray is a Linux desktop interface.
//
// Parameters:
//   - _: the context, unused.
//   - _: the snapshots, unused.
//
// Returns:
//   - error: always nil.
func (i *Icon) Run(context.Context, <-chan playback.State) error {
	return nil
}
