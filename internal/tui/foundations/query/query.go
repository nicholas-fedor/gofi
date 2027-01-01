// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package query

import tea "charm.land/bubbletea/v2"

// CellSize asks for the cell size in pixels, with CSI 16 t.
const CellSize = "\x1b[16t"

// Terminal asks the terminal a question whose answer the model gets as a message.
//
// The program reads an outstanding answer before it gives the terminal up, to a passphrase prompt or
// to the shell. It would otherwise show there as typed text.
//
// Parameters:
//   - question: the escape sequences that ask, or a value that prints as them once they are written.
//
// Returns:
//   - tea.Cmd: the command that asks.
func Terminal(question any) tea.Cmd {
	// The program waits for answers only within a second of a question of its own, and does not count
	// one written with [tea.Raw]. The cursor's color is a question it counts, whose answer gofi ignores.
	// It goes first, so gofi never quits between the two with only the other one asked.
	return tea.Sequence(tea.RequestCursorColor, tea.Raw(question))
}
