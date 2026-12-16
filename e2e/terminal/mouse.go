// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package terminal

import (
	"fmt"
	"time"
)

// Mouse buttons, numbered as the SGR encoding of mouse events numbers them.
const (
	// sgrLeft is the left button.
	sgrLeft = 0
	// sgrMotion is added to the button held during a motion.
	sgrMotion = 32
	// sgrWheelUp is a step of the wheel up.
	sgrWheelUp = 64
	// sgrWheelDown is a step of the wheel down.
	sgrWheelDown = 65
)

// Mouse timing.
const (
	// doubleGap is the pause between the two clicks of a double-click, well inside gofi's
	// 400 ms.
	doubleGap = 50 * time.Millisecond
)

// mouseSequence returns the bytes an xterm sends in SGR mouse mode for a press, a release, a
// motion or a wheel step at a cell. The cell counts from 0, and the sequence from 1.
//
// Parameters:
//   - button: the SGR button number, such as 0 for the left button, or 32 for a drag with the
//     left button down.
//   - col: the column.
//   - row: the row.
//   - final: 'M' for a press, a motion or a wheel step, and 'm' for a release.
//
// Returns:
//   - string: the escape sequence.
func mouseSequence(button, col, row int, final byte) string {
	return fmt.Sprintf("\x1b[<%d;%d;%d%c", button, col+1, row+1, final)
}

// Click presses and releases the left button at a cell, counted from 0.
//
// Parameters:
//   - col: the column.
//   - row: the row.
//
// Returns:
//   - error: the write failure.
func (t *Term) Click(col, row int) error {
	err := t.write(mouseSequence(sgrLeft, col, row, 'M') + mouseSequence(sgrLeft, col, row, 'm'))
	if err != nil {
		return err
	}

	time.Sleep(keyGap)

	return nil
}

// DoubleClick clicks a cell twice, 50 ms apart.
//
// Parameters:
//   - col: the column.
//   - row: the row.
//
// Returns:
//   - error: the write failure.
func (t *Term) DoubleClick(col, row int) error {
	err := t.Click(col, row)
	if err != nil {
		return err
	}

	time.Sleep(doubleGap)

	return t.Click(col, row)
}

// Drag presses the left button at one cell and moves to another with it held. Then it releases
// the button there.
//
// Parameters:
//   - fromCol: the column of the press.
//   - fromRow: the row of the press.
//   - toCol: the column of the release.
//   - toRow: the row of the release.
//
// Returns:
//   - error: the write failure.
func (t *Term) Drag(fromCol, fromRow, toCol, toRow int) error {
	err := t.write(mouseSequence(sgrLeft, fromCol, fromRow, 'M') + mouseSequence(sgrLeft+sgrMotion, toCol, toRow, 'M') +
		mouseSequence(sgrLeft, toCol, toRow, 'm'))
	if err != nil {
		return err
	}

	time.Sleep(keyGap)

	return nil
}

// WheelDown turns the wheel a step down over a cell.
//
// Parameters:
//   - col: the column.
//   - row: the row.
//
// Returns:
//   - error: the write failure.
func (t *Term) WheelDown(col, row int) error {
	return t.wheel(sgrWheelDown, col, row)
}

// WheelUp turns the wheel a step up over a cell.
//
// Parameters:
//   - col: the column.
//   - row: the row.
//
// Returns:
//   - error: the write failure.
func (t *Term) WheelUp(col, row int) error {
	return t.wheel(sgrWheelUp, col, row)
}

// wheel sends a step of the wheel over a cell.
//
// Parameters:
//   - button: 64 for a step up or 65 for a step down.
//   - col: the column.
//   - row: the row.
//
// Returns:
//   - error: the write failure.
func (t *Term) wheel(button, col, row int) error {
	err := t.write(mouseSequence(button, col, row, 'M'))
	if err != nil {
		return err
	}

	time.Sleep(keyGap)

	return nil
}
