// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package control

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// percent converts between a percentage and a gain.
const percent = 100

// errBadVolume is returned for a volume that does not parse.
var errBadVolume = errors.New("volume must be a percentage such as 70, +5, or -10")

// setVolume sets the volume.
//
// Parameters:
//   - ctx: bounds the calls.
//   - player: the running gofi.
//   - arg: the percentage, absolute or relative.
//
// Returns:
//   - error: the volume or call failure.
func setVolume(ctx context.Context, player Player, arg string) error {
	st, err := player.Status(ctx)
	if err != nil {
		return fmt.Errorf("volume: %w", err)
	}

	target, err := parseVolume(arg, st.Volume)
	if err != nil {
		return err
	}

	return wrap("volume", player.SetVolume(ctx, target))
}

// parseVolume returns the gain a volume argument sets. A leading + or - changes the
// current volume by that many percent.
//
// Parameters:
//   - arg: the percentage, optionally followed by %.
//   - current: the current gain, for relative changes.
//
// Returns:
//   - float64: the gain from 0 to 1.
//   - error: a failure showing the accepted forms when the argument does not parse.
func parseVolume(arg string, current float64) (float64, error) {
	body := strings.TrimSuffix(arg, "%")
	relative := strings.HasPrefix(body, "+") || strings.HasPrefix(body, "-")

	value, err := strconv.ParseFloat(body, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: %q", errBadVolume, arg)
	}

	target := value / percent
	if relative {
		target += current
	}

	return min(max(target, 0), 1), nil
}
