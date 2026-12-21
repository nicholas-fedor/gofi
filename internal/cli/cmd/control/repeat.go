// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package control

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/playback/remote"
)

// setRepeat sets the repeat mode.
//
// Parameters:
//   - ctx: bounds the call.
//   - player: the running gofi.
//   - arg: off, all, or one.
//
// Returns:
//   - error: the mode or call failure.
func setRepeat(ctx context.Context, player Player, arg string) error {
	mode, err := remote.ParseRepeat(arg)
	if err != nil {
		return fmt.Errorf("repeat: %w", err)
	}

	return wrap("repeat", player.SetRepeat(ctx, mode))
}
