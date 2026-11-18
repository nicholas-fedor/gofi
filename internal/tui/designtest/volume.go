// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"math"

	"github.com/stretchr/testify/mock"
)

// volumeRounding is how far a volume [VolumeNear] matches may lie from the one it wants.
const volumeRounding = 1e-9

// VolumeNear matches a volume argument of a mock call within 1e-9 of want.
//
// The TUI adds and subtracts volume steps, so a volume it sets can miss the exact value by a
// floating-point rounding.
//
// Parameters:
//   - want: the expected volume.
//
// Returns:
//   - any: a mock argument matcher.
func VolumeNear(want float64) any {
	return mock.MatchedBy(func(v float64) bool { return math.Abs(v-want) < volumeRounding })
}
