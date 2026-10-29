// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package format

import (
	"math"
	"strconv"
)

// Gains in dB, as the Now playing board writes a ReplayGain of −7.1 dB.
const (
	// Minus comes before a gain below zero. It is the minus sign U+2212, as the board writes it.
	Minus = "−"
	// Plus comes before a gain above zero.
	Plus = "+"
	// DecibelUnit follows a gain.
	DecibelUnit = " dB"
	// decibelTenths is how many steps a dB of gain shows in: one decimal place.
	decibelTenths = 10
)

// Decibels formats a gain to one decimal place with the minus sign the board writes, such as
// −7.1 dB or +3.2 dB. A gain that rounds to zero reads 0.0 dB, with no sign.
//
// Parameters:
//   - db: the gain in dB.
//
// Returns:
//   - string: the gain.
func Decibels(db float64) string {
	tenths := math.Round(db * decibelTenths)
	text := strconv.FormatFloat(math.Abs(tenths)/decibelTenths, 'f', 1, 64) + DecibelUnit

	switch {
	case tenths < 0:
		return Minus + text
	case tenths > 0:
		return Plus + text
	default:
		return text
	}
}
