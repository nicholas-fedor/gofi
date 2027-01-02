// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package graphics

import (
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi/kitty"
)

// Terminal is what the environment tells of where gofi runs.
type Terminal struct {
	// Tmux reports gofi running inside tmux, which passes the probe on when its allow-passthrough
	// option is on.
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

// Answers holds what the terminal answered the probe. Inside tmux the name and the kitty graphics
// answer are those of the terminal tmux runs in.
type Answers struct {
	// Name is the terminal's name and version, such as kitty(0.49.2), or "" when it gave none.
	Name string
	// Cell is the cell size in pixels, or the zero size when the terminal gave none.
	Cell Size
	// Kitty reports the terminal took the kitty graphics query.
	Kitty bool
	// Placeholders reports the terminal said it draws PNG images at kitty graphics Unicode placeholders.
	Placeholders bool
	// Sixel reports the last attributes answer lists sixel. Inside tmux, that answer can be from tmux
	// or from the terminal it runs in.
	Sixel bool
	// PickedSixel reports that Bubble Tea's own pick is sixel. Inside tmux, it picks sixel only when
	// tmux and the terminal it runs in both list it.
	PickedSixel bool
	// complete reports that the last answer to the probe arrived. The name and the kitty graphics answer
	// do not change after it.
	complete bool
}

// Parts of the answers.
const (
	// sixelAttribute is the primary device attribute of a terminal that draws sixel.
	sixelAttribute = 4
	// graphicsOK is the kitty graphics answer to a query the terminal took.
	graphicsOK = "OK"
)

// placeholderTerminals are the names, in lower case, that start the versions of the terminals known
// to draw kitty graphics Unicode placeholders. Some of their versions cannot say so themselves, such as
// kitty before 0.50.
//
// Others take kitty graphics without placeholders, such as Konsole, WezTerm, and VS Code. They draw an
// upload at the cursor and measure placeholders as wide characters, which breaks the frame.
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

// Known reports whether the size has both sides.
//
// Returns:
//   - bool: whether the size is known.
func (s Size) Known() bool {
	return s.Width > 0 && s.Height > 0
}

// Attributes takes the primary device attributes.
//
// Parameters:
//   - attrs: the attributes.
func (a *Answers) Attributes(attrs []int) {
	a.Sixel = slices.Contains(attrs, sixelAttribute)
}

// CellSize takes the cell size in pixels.
//
// Parameters:
//   - width: the cell's width.
//   - height: the cell's height.
func (a *Answers) CellSize(width, height int) {
	a.Cell = Size{Width: width, Height: height}
}

// Complete marks the probe's last answer as taken. Windows can answer the attributes itself and pass on
// the name and the kitty graphics answer of a terminal behind it later, which then do not count.
func (a *Answers) Complete() {
	a.complete = true
}

// Graphics takes an answer to one of the probe's two kitty graphics queries. gofi's uploads and deletes
// ask the terminal not to answer.
//
// The first query is for kitty graphics at all. The second is for PNG images at Unicode placeholders, and
// its answer repeats the keys of what the terminal supports.
//
// Parameters:
//   - keys: the keys of the answer.
//   - payload: the answer, such as OK or an error.
func (a *Answers) Graphics(keys *kitty.Options, payload string) {
	if payload != graphicsOK || a.complete {
		return
	}

	a.Kitty = true
	a.Placeholders = a.Placeholders || keys.VirtualPlacement && keys.Format == kitty.PNG
}

// Version takes the terminal's name and version, unless the probe has its last answer.
//
// Parameters:
//   - name: the name and version.
func (a *Answers) Version(name string) {
	if !a.complete {
		a.Name = name
	}
}

// Choose picks the protocol covers draw with. A forced mode is taken as it is, and auto takes the
// first that fits:
//   - kitty graphics for a terminal that says it draws their placeholders, or is known to and took the
//     query.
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
	case answers.Placeholders, answers.Kitty && named(answers.Name, placeholderTerminals...):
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
	if term.Tmux {
		return answers.PickedSixel && answers.Cell.Known()
	}

	return answers.Sixel && answers.Cell.Known()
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
