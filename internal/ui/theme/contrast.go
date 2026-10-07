// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"image/color"
	"math"
)

// WCAG relative luminance constants.
const (
	linearThreshold = 0.04045
	linearScale     = 12.92
	gammaOffset     = 0.055
	gammaScale      = 1.055
	gammaExponent   = 2.4
	redWeight       = 0.2126
	greenWeight     = 0.7152
	blueWeight      = 0.0722
	flare           = 0.05
	channelMax      = 255
)

// Contrast returns the WCAG contrast ratio between two colors, from 1 to 21.
func Contrast(a, b color.RGBA) float64 {
	la, lb := luminance(a), luminance(b)

	return (max(la, lb) + flare) / (min(la, lb) + flare)
}

// luminance returns the WCAG relative luminance of c.
func luminance(c color.RGBA) float64 {
	return redWeight*linear(c.R) + greenWeight*linear(c.G) + blueWeight*linear(c.B)
}

// linear converts an sRGB channel to linear light.
func linear(channel uint8) float64 {
	v := float64(channel) / channelMax
	if v <= linearThreshold {
		return v / linearScale
	}

	return math.Pow((v+gammaOffset)/gammaScale, gammaExponent)
}
