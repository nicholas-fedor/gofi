// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package terminal

import (
	"io"

	"charm.land/cvt"
	"github.com/charmbracelet/x/ansi"
)

// textAttributes are the primary device attributes of a VT220 with 132 columns and color. They list no
// sixel, which is attribute 4.
const textAttributes = "\x1b[?62;1;22c"

// newEmulator returns a terminal emulator that tells gofi it draws text alone.
//
// The emulator itself lists sixel, for which gofi sends covers and icons as pictures. The tests read
// the screen's cells, where a picture leaves nothing to read.
//
// Parameters:
//   - width: the width in cells.
//   - height: the height in cells.
//
// Returns:
//   - *cvt.Emulator: the emulator.
func newEmulator(width, height int) *cvt.Emulator {
	emu := cvt.NewEmulator(width, height)

	// The handler registered last runs first, so this one answers in place of the built-in one.
	emu.RegisterCsiHandler('c', func(ansi.Params) bool {
		_, err := io.WriteString(emu.InputPipe(), textAttributes)

		return err == nil
	})

	return emu
}
