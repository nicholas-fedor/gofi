// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package control

import (
	"context"
	"errors"
	"fmt"
)

// errBadShuffle is returned for a shuffle argument other than on or off.
var errBadShuffle = errors.New("shuffle must be on or off")

// setShuffle turns shuffle on or off, or flips it with no argument.
//
// Parameters:
//   - ctx: bounds the calls.
//   - player: the running gofi.
//   - args: on, off, or nothing.
//
// Returns:
//   - error: the argument or call failure.
func setShuffle(ctx context.Context, player Player, args []string) error {
	var on bool

	switch {
	case len(args) == 0:
		st, err := player.Status(ctx)
		if err != nil {
			return fmt.Errorf("shuffle: %w", err)
		}

		on = !st.Shuffle
	case args[0] == "on":
		on = true
	case args[0] == "off":
		on = false
	default:
		return fmt.Errorf("%w: %q", errBadShuffle, args[0])
	}

	return wrap("shuffle", player.SetShuffle(ctx, on))
}
