// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package terminal

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestInputExited covers keys and mouse input for a gofi that has exited. Each fails, since nothing reads
// what it would send.
func TestInputExited(t *testing.T) {
	t.Parallel()

	// tests maps each input to what sends it.
	tests := map[string]func(term *Term) error{
		"keys":         func(term *Term) error { return term.Press("q") },
		"text":         func(term *Term) error { return term.Type("mezz") },
		"click":        func(term *Term) error { return term.Click(9, 4) },
		"double-click": func(term *Term) error { return term.DoubleClick(9, 4) },
		"drag":         func(term *Term) error { return term.Drag(2, 3, 79, 23) },
		"wheel":        func(term *Term) error { return term.WheelDown(2, 3) },
	}

	for name, send := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			exited := make(chan struct{})
			close(exited)

			term := &Term{emu: newEmulator(defaultWidth, defaultHeight), exited: exited}

			require.ErrorIs(t, send(term), ErrExited)
		})
	}
}
