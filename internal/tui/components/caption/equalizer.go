// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package caption

import "github.com/nicholas-fedor/gofi/internal/audio/eq"

// Copy of the equalizer, from the Settings Playback and Equalizer boards.
const (
	// EqualizerLabel names the equalizer, as the Playback row and the dialog's title.
	EqualizerLabel = "Equalizer"
	// customCurveLabel names a curve no preset has.
	customCurveLabel = "Custom"
)

// CurveName returns how the Settings view and the Equalizer dialog name a curve: the name of the
// preset it is, or Custom.
//
// Parameters:
//   - curve: the curve.
//
// Returns:
//   - string: the name.
func CurveName(curve *eq.Curve) string {
	if name, ok := curve.Named(); ok {
		return name
	}

	return customCurveLabel
}
