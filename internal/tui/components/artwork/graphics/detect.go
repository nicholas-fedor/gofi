// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package graphics

import (
	"slices"
	"strings"
)

// Terminal is what the environment tells of where gofi runs.
type Terminal struct {
	// Tmux reports gofi running inside tmux, which the probe asks through.
	Tmux bool
	// Hidden reports gofi running inside a multiplexer the probe cannot see through, such as GNU
	// screen or zellij, where auto draws blocks.
	Hidden bool
}

// Size is the size of a terminal cell in pixels.
type Size struct {
	// Width is the cell's width.
	Width int
	// Height is the cell's height.
	Height int
}

// Answers holds what the terminal answered the probe. Inside tmux the name, the kitty graphics
// answer, and the attributes are those of the terminal tmux runs in.
type Answers struct {
	// Name is the terminal's name and version, such as kitty(0.49.2), or "" when it gave none.
	Name string
	// Cell is the cell size in pixels, or the zero size when the terminal gave none.
	Cell Size
	// Kitty reports the terminal took the kitty graphics query.
	Kitty bool
	// Sixel reports the terminal lists sixel among its attributes.
	Sixel bool
	// muxSixel reports that tmux lists sixel among its own attributes, as it must to pass a sixel
	// on.
	muxSixel bool
	// muxed reports that the probe went through tmux, which answers the first attributes itself.
	muxed bool
	// seen counts the attributes answers taken.
	seen int
}

// Parts of the answers.
const (
	// sixelAttribute is the primary device attribute of a terminal that draws sixel.
	sixelAttribute = 4
	// graphicsOK is the kitty graphics answer to a query the terminal took.
	graphicsOK = "OK"
)

// placeholderTerminals are the names, in lower case, that start the versions of the terminals known
// to draw kitty graphics Unicode placeholders.
//
// Others take kitty graphics, such as Konsole, WezTerm, and VS Code. They draw an upload at the
// cursor and measure placeholders as wide characters, which breaks the frame. The auto mode never
// sends them kitty graphics for that reason.
var placeholderTerminals = []string{"kitty", "ghostty"}

// TerminalOf reads where gofi runs from its environment.
//
// Parameters:
//   - getenv: reads an environment variable, such as the [tea.EnvMsg] the program sends.
//
// Returns:
//   - Terminal: where gofi runs.
func TerminalOf(getenv func(string) string) Terminal {
	return Terminal{
		Tmux:   getenv("TMUX") != "",
		Hidden: getenv("STY") != "" || getenv("ZELLIJ") != "",
	}
}

// NewAnswers returns the answers to a probe before any arrive.
//
// Parameters:
//   - muxed: whether the probe went through tmux.
//
// Returns:
//   - Answers: no answers yet.
func NewAnswers(muxed bool) Answers {
	return Answers{
		Name: "", Cell: Size{Width: 0, Height: 0}, Kitty: false, Sixel: false, muxSixel: false, muxed: muxed,
		seen: 0,
	}
}

// Known reports whether the size has both sides.
//
// Returns:
//   - bool: whether the size is known.
func (s Size) Known() bool {
	return s.Width > 0 && s.Height > 0
}

// Attributes takes the primary device attributes, which outside tmux are the last answer. Inside
// tmux the first are tmux's own, and the second the terminal's, which are the last.
//
// Parameters:
//   - attrs: the attributes.
//
// Returns:
//   - bool: whether the probe has every answer it will get.
func (a *Answers) Attributes(attrs []int) bool {
	a.seen++

	sixel := slices.Contains(attrs, sixelAttribute)

	if a.muxed && a.seen == 1 {
		a.muxSixel = sixel

		return false
	}

	a.Sixel = sixel

	return true
}

// CellSize takes the cell size in pixels.
//
// Parameters:
//   - width: the cell's width.
//   - height: the cell's height.
func (a *Answers) CellSize(width, height int) {
	a.Cell = Size{Width: width, Height: height}
}

// Graphics takes an answer to a kitty graphics command. Only the answer to the probe's query
// counts, and only when the terminal took it.
//
// Parameters:
//   - id: the image ID the answer names.
//   - payload: the answer, such as OK or an error.
func (a *Answers) Graphics(id int, payload string) {
	if id == ProbeID && payload == graphicsOK {
		a.Kitty = true
	}
}

// Version takes the terminal's name and version.
//
// Parameters:
//   - name: the name and version.
func (a *Answers) Version(name string) {
	a.Name = name
}

// Choose picks the protocol covers draw with. A forced mode is taken as it is, and auto takes the
// first that fits:
//   - kitty graphics for a terminal known to draw its placeholders that took the query.
//   - iTerm2 inline images for iTerm2 outside tmux, which does not pass them on.
//   - sixel for a terminal that lists it and gave its cell size. When gofi runs inside tmux,
//     tmux must list sixel too.
//   - blocks otherwise.
//
// Parameters:
//   - mode: the ui.cover_art setting.
//   - term: where gofi runs.
//   - answers: what the terminal answered, which can be nothing.
//
// Returns:
//   - Protocol: the protocol.
func Choose(mode Mode, term Terminal, answers *Answers) Protocol {
	switch mode {
	case forceKitty:
		return Kitty
	case forceSixel:
		return Sixel
	case ForceBlocks:
		return Blocks
	case Auto:
		return chooseAuto(term, answers)
	default:
		return chooseAuto(term, answers)
	}
}

// chooseAuto picks the protocol auto draws with, as [Choose] describes.
//
// Parameters:
//   - term: where gofi runs.
//   - answers: what the terminal answered.
//
// Returns:
//   - Protocol: the protocol.
func chooseAuto(term Terminal, answers *Answers) Protocol {
	switch {
	case term.Hidden:
		return Blocks
	case answers.Kitty && named(answers.Name, placeholderTerminals...):
		return Kitty
	case !term.Tmux && named(answers.Name, iterm2Text):
		// iTerm2 also lists sixel, but some of its versions report the size of a cell in points and
		// draw sixel in pixels, which are half as large on a Retina display. Its own protocol takes
		// a size in cells.
		return ITerm2
	case drawsSixel(term, answers):
		return Sixel
	default:
		return Blocks
	}
}

// drawsSixel reports whether a terminal draws sixel images at the size of a tile. That takes the
// size of a cell, and in tmux, tmux must draw them too.
//
// Parameters:
//   - term: where gofi runs.
//   - answers: what the terminal answered.
//
// Returns:
//   - bool: whether it draws them.
func drawsSixel(term Terminal, answers *Answers) bool {
	return answers.Sixel && answers.Cell.Known() && (!term.Tmux || answers.muxSixel)
}

// named reports whether a terminal is one of those with a name.
//
// Parameters:
//   - version: the terminal's name and version, such as kitty(0.42.1).
//   - names: the names in lower case.
//
// Returns:
//   - bool: whether the version starts with one of the names, in any case.
func named(version string, names ...string) bool {
	lower := strings.ToLower(version)

	return slices.ContainsFunc(names, func(name string) bool { return strings.HasPrefix(lower, name) })
}
