// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package terminal

import (
	"time"

	"charm.land/cvt"
)

// doubleGap is the pause between the two clicks of a double-click, which is well inside gofi's
// 400 ms.
const doubleGap = 50 * time.Millisecond

// Click presses and releases the left button at a cell, counted from 0.
//
// Parameters:
//   - col: the column.
//   - row: the row.
//
// Returns:
//   - error: [ErrExited].
func (t *Term) Click(col, row int) error {
	return t.sendMouse(
		cvt.MouseClick{X: col, Y: row, Button: cvt.MouseLeft, Mod: 0},
		cvt.MouseRelease{X: col, Y: row, Button: cvt.MouseLeft, Mod: 0},
	)
}

// DoubleClick clicks a cell twice, 50 ms apart.
//
// Parameters:
//   - col: the column.
//   - row: the row.
//
// Returns:
//   - error: [ErrExited].
func (t *Term) DoubleClick(col, row int) error {
	err := t.Click(col, row)
	if err != nil {
		return err
	}

	time.Sleep(doubleGap)

	return t.Click(col, row)
}

// Drag presses the left button at one cell, moves to another with it held, and releases it there.
//
// Parameters:
//   - fromCol: the column of the press.
//   - fromRow: the row of the press.
//   - toCol: the column of the release.
//   - toRow: the row of the release.
//
// Returns:
//   - error: [ErrExited].
func (t *Term) Drag(fromCol, fromRow, toCol, toRow int) error {
	return t.sendMouse(
		cvt.MouseClick{X: fromCol, Y: fromRow, Button: cvt.MouseLeft, Mod: 0},
		cvt.MouseMotion{X: toCol, Y: toRow, Button: cvt.MouseLeft, Mod: 0},
		cvt.MouseRelease{X: toCol, Y: toRow, Button: cvt.MouseLeft, Mod: 0},
	)
}

// WheelDown turns the wheel a step down over a cell.
//
// Parameters:
//   - col: the column.
//   - row: the row.
//
// Returns:
//   - error: [ErrExited].
func (t *Term) WheelDown(col, row int) error {
	return t.sendMouse(cvt.MouseWheel{X: col, Y: row, Button: cvt.MouseWheelDown, Mod: 0})
}

// WheelUp turns the wheel a step up over a cell.
//
// Parameters:
//   - col: the column.
//   - row: the row.
//
// Returns:
//   - error: [ErrExited].
func (t *Term) WheelUp(col, row int) error {
	return t.sendMouse(cvt.MouseWheel{X: col, Y: row, Button: cvt.MouseWheelUp, Mod: 0})
}

// sendMouse sends mouse events to gofi as it asked for them, in cells or in pixels, and then waits
// as long as after a key press. A gofi that asked for no mouse gets none.
//
// The emulator sends them after its answers to the queries gofi made before them, so gofi knows by
// then which of the two they are in.
//
// Parameters:
//   - events: the events, in order.
//
// Returns:
//   - error: [ErrExited].
func (t *Term) sendMouse(events ...cvt.Mouse) error {
	err := t.takesInput()
	if err != nil {
		return err
	}

	t.mu.Lock()

	for _, event := range events {
		t.emu.SendMouse(event)
	}

	t.mu.Unlock()
	time.Sleep(keyGap)

	return nil
}
