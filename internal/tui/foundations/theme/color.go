// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"encoding/hex"
	"errors"
	"fmt"
	"image/color"
	"math"

	"github.com/charmbracelet/x/ansi"
)

// namedColor pairs one of the 16 ANSI colors with its name in a theme file.
type namedColor struct {
	// name is the name in a theme file, such as "bright-black".
	name string
	// color is the ANSI color.
	color ansi.BasicColor
}

const (
	// hexLen is the length of a "#RRGGBB" color.
	hexLen = 7
	// opaque is the alpha of a solid color.
	opaque = 0xFF
	// channelShift turns a 16-bit channel of [color.Color.RGBA] into its 8-bit value.
	channelShift = 8
	// defaultName is the theme file name of the terminal's default foreground or background.
	defaultName = "default"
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

var (
	// errBadColor is returned for a theme color that is not "#RRGGBB", an ANSI color name, or
	// "default".
	errBadColor = errors.New("color is not #RRGGBB, an ANSI color name or default")
	// errBadHex is returned for a color that is not "#RRGGBB".
	errBadHex = errors.New("color is not #RRGGBB")
)

// ParseHex parses "#RRGGBB".
//
// Parameters:
//   - value: the color as "#RRGGBB", in either case.
//
// Returns:
//   - [color.RGBA]: the opaque color.
//   - error: an error for a value that is not "#RRGGBB".
func ParseHex(value string) (color.RGBA, error) {
	if len(value) != hexLen || value[0] != '#' {
		return color.RGBA{}, fmt.Errorf("%w: %q", errBadHex, value)
	}

	rgb, err := hex.DecodeString(value[1:])
	if err != nil {
		return color.RGBA{}, fmt.Errorf("%w: %q", errBadHex, value)
	}

	return color.RGBA{R: rgb[0], G: rgb[1], B: rgb[2], A: opaque}, nil
}

// Hex formats c as "#RRGGBB".
//
// Parameters:
//   - c: the color.
//
// Returns:
//   - string: the color as "#RRGGBB", in upper case.
func Hex(c color.RGBA) string {
	return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
}

// ansiColors returns the 16 ANSI colors with their theme file names, in palette order.
//
// Returns:
//   - []namedColor: black to white and then bright black to bright white.
func ansiColors() []namedColor {
	return []namedColor{
		{name: "black", color: ansi.Black},
		{name: "red", color: ansi.Red},
		{name: "green", color: ansi.Green},
		{name: "yellow", color: ansi.Yellow},
		{name: "blue", color: ansi.Blue},
		{name: "magenta", color: ansi.Magenta},
		{name: "cyan", color: ansi.Cyan},
		{name: "white", color: ansi.White},
		{name: "bright-black", color: ansi.BrightBlack},
		{name: "bright-red", color: ansi.BrightRed},
		{name: "bright-green", color: ansi.BrightGreen},
		{name: "bright-yellow", color: ansi.BrightYellow},
		{name: "bright-blue", color: ansi.BrightBlue},
		{name: "bright-magenta", color: ansi.BrightMagenta},
		{name: "bright-cyan", color: ansi.BrightCyan},
		{name: "bright-white", color: ansi.BrightWhite},
	}
}

// parseColor parses a theme color, which is one of these:
//   - "#RRGGBB" for a fixed color.
//   - the name of one of the 16 ANSI colors, such as "cyan" or "bright-black", for that color of
//     the terminal's palette.
//   - "default" for the terminal's default foreground or background.
//
// Parameters:
//   - value: the color as a theme file gives it.
//
// Returns:
//   - [color.Color]: a [color.RGBA] for "#RRGGBB", an [ansi.BasicColor] for an ANSI color
//     name, or nil for "default".
//   - error: for any other value, a failure that says the value is not a theme color.
func parseColor(value string) (color.Color, error) {
	if value == defaultName {
		return nil, nil //nolint:nilnil // A nil color is the terminal's default, a valid theme color.
	}

	for _, named := range ansiColors() {
		if value == named.name {
			return named.color, nil
		}
	}

	rgb, err := ParseHex(value)
	if err != nil {
		return nil, fmt.Errorf("%w: %q", errBadColor, value)
	}

	return rgb, nil
}

// formatColor formats a theme color in the form a theme file gives it.
//
// Parameters:
//   - value: the color, which is a [color.RGBA], an [ansi.BasicColor], or nil for the terminal's
//     default.
//
// Returns:
//   - string: "default" for nil, the theme file name of an ANSI color, or "#RRGGBB" for any
//     other color.
func formatColor(value color.Color) string {
	switch value := value.(type) {
	case nil:
		return defaultName
	case color.RGBA:
		return Hex(value)
	default:
		for _, named := range ansiColors() {
			if value == named.color {
				return named.name
			}
		}

		red, green, blue, _ := value.RGBA()

		return fmt.Sprintf("#%02X%02X%02X", red>>channelShift, green>>channelShift, blue>>channelShift)
	}
}

// contrast returns the WCAG contrast ratio between two colors, from 1 to 21.
//
// Parameters:
//   - a: one color.
//   - b: the other color.
//
// Returns:
//   - float64: the ratio, which is the same in either order.
func contrast(a, b color.RGBA) float64 {
	la, lb := Luminance(a), Luminance(b)

	return (max(la, lb) + flare) / (min(la, lb) + flare)
}

// Luminance returns the WCAG relative luminance of c.
//
// Parameters:
//   - c: the color.
//
// Returns:
//   - float64: the luminance, from 0 for black to 1 for white.
func Luminance(c color.RGBA) float64 {
	return redWeight*linear(c.R) + greenWeight*linear(c.G) + blueWeight*linear(c.B)
}

// linear converts an sRGB channel to linear light.
//
// Parameters:
//   - channel: the channel's value.
//
// Returns:
//   - float64: the light, from 0 to 1.
func linear(channel uint8) float64 {
	v := float64(channel) / channelMax
	if v <= linearThreshold {
		return v / linearScale
	}

	return math.Pow((v+gammaOffset)/gammaScale, gammaExponent)
}
