// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package graphics

// Protocol is how the terminal draws cover art.
type Protocol int

// Mode is the ui.cover_art setting: the protocol to pick, or auto to pick one from the
// terminal's answers.
type Mode int

// Protocols.
const (
	// Blocks draws covers as half-block pixels, two to a cell, which every terminal shows.
	Blocks Protocol = iota + 1
	// Kitty draws covers with kitty graphics Unicode placeholders.
	Kitty
	// Sixel draws covers as sixel images over cells the frame keeps blank.
	Sixel
)

// Modes.
const (
	// Auto picks the kitty graphics protocol or sixel where the terminal has them, and blocks elsewhere.
	Auto Mode = iota + 1
	// forceKitty draws with kitty graphics whatever the terminal answers.
	forceKitty
	// forceSixel draws with sixel whatever the terminal answers.
	forceSixel
	// ForceBlocks draws half blocks without a probe of the terminal.
	ForceBlocks
)

// Setting values of the modes, as ui.cover_art holds them.
const (
	// autoText is the value of [Auto].
	autoText = "auto"
	// kittyText is the value of the forced kitty mode, and the name of [Kitty].
	kittyText = "kitty"
	// sixelText is the value of the forced sixel mode, and the name of [Sixel].
	sixelText = "sixel"
	// blocksText is the value of [ForceBlocks], and the name of [Blocks].
	blocksText = "blocks"
)

// ParseMode reads a ui.cover_art value. A value it does not know is auto, so a setting written
// by a newer gofi still draws covers.
//
// Parameters:
//   - text: the setting's value.
//
// Returns:
//   - Mode: the mode.
func ParseMode(text string) Mode {
	switch text {
	case kittyText:
		return forceKitty
	case sixelText:
		return forceSixel
	case blocksText:
		return ForceBlocks
	default:
		return Auto
	}
}

// String returns the protocol's name: kitty, sixel or blocks.
//
// Returns:
//   - string: the name.
func (p Protocol) String() string {
	switch p {
	case Kitty:
		return kittyText
	case Sixel:
		return sixelText
	case Blocks:
		return blocksText
	default:
		return blocksText
	}
}

// String returns the mode as ui.cover_art holds it.
//
// Returns:
//   - string: auto, kitty, sixel or blocks.
func (m Mode) String() string {
	switch m {
	case forceKitty:
		return kittyText
	case forceSixel:
		return sixelText
	case ForceBlocks:
		return blocksText
	case Auto:
		return autoText
	default:
		return autoText
	}
}
