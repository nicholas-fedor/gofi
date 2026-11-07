// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package terminal runs a program in a pseudo-terminal whose output feeds an in-memory terminal
// emulator, and acts on it as a person would. The emulator answers the program's terminal queries
// as a dark xterm would.
//
// [Spawn] starts the program as a [Term]. [Term.Screen] and [Term.Text] read the screen as text,
// and [Term.Cell] reads colors and attributes. [Term.Press], [Term.Type], [Term.Resize] and the
// mouse calls [Term.Click], [Term.DoubleClick], [Term.Drag], [Term.WheelUp] and [Term.WheelDown]
// act on it, sending the mouse as an xterm does in SGR mode. [Term.Wait] and [Term.WaitFor] wait
// for the screen, and [Locate] finds the cell to click from the screen's text. [Term.Close] quits
// with ctrl+c and reports a panic or an exit with an error.
//
// Every file but this one is behind the e2e build tag.
package terminal
