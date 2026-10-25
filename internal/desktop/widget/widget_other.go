// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !linux

package widget

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// Run does nothing: the Plasma widget runs only on Linux desktops.
//
// Parameters:
//   - _: the context, unused.
//   - _: the snapshots, unused.
//
// Returns:
//   - error: nil.
func (o *Object) Run(context.Context, <-chan playback.State) error {
	return nil
}
