// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package graphics

// Protocol is how the terminal draws cover art.
type Protocol int

// Mode is the ui.cover_art setting, which is the protocol to pick, or auto to pick one from the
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
	// ITerm2 draws covers as iTerm2 inline images over cells the frame keeps blank.
	ITerm2
)

// Modes.
const (
	// Auto picks the kitty graphics protocol, iTerm2 inline images, or sixel where the terminal
	// has them, and blocks elsewhere.
	Auto Mode = iota + 1
	// forceKitty draws with kitty graphics whatever the terminal answers.
	forceKitty
	// forceSixel draws with sixel whatever the terminal answers.
	forceSixel
	// ForceBlocks draws half blocks without a probe of the terminal.
	ForceBlocks
)

// Setting values of the modes.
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

// iterm2Text is the name of [ITerm2], which only the auto mode picks, and of the terminal it is for.
const iterm2Text = "iterm2"

// ParseMode reads a ui.cover_art value. A value it does not know is auto, so a setting written by a
// newer gofi still draws covers.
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

// Painted reports whether the protocol draws images over cells the frame keeps blank, once the frame
// is on the screen, rather than as the text of its cells.
//
// Returns:
//   - bool: true for [Sixel] and [ITerm2].
func (p Protocol) Painted() bool {
	return p == Sixel || p == ITerm2
}

// Pixels reports whether the protocol draws pictures at the terminal's own pixel resolution.
//
// Returns:
//   - bool: false for [Blocks] and before a protocol is known.
func (p Protocol) Pixels() bool {
	return p == Kitty || p.Painted()
}

// String returns the protocol's name, which is kitty, sixel, iterm2, or blocks.
//
// Returns:
//   - string: the name.
func (p Protocol) String() string {
	switch p {
	case Kitty:
		return kittyText
	case Sixel:
		return sixelText
	case ITerm2:
		return iterm2Text
	case Blocks:
		return blocksText
	default:
		return blocksText
	}
}

// String returns the mode as ui.cover_art holds it.
//
// Returns:
//   - string: auto, kitty, sixel, or blocks.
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
