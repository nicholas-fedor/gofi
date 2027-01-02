// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package terminal

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
)

// TestMouse covers the bytes sent for each mouse action, as gofi asked for the mouse. Cells and
// pixels both count from 1, and a cell is 10 by 20 pixels. A gofi that asked for no mouse gets none.
func TestMouse(t *testing.T) {
	t.Parallel()

	const (
		cells  = ansi.SetModeMouseAnyEvent + ansi.SetModeMouseExtSgr
		pixels = cells + ansi.SetModeMouseExtSgrPixel
	)

	// tests maps each case to what gofi asked for, the action, and what gofi gets.
	tests := map[string]struct {
		act   func(term *Term) error
		asked string
		want  string
	}{
		"click in cells": {
			asked: cells, act: func(term *Term) error { return term.Click(9, 4) }, want: "\x1b[<0;10;5M\x1b[<0;10;5m",
		},
		"click in pixels": {
			asked: pixels, act: func(term *Term) error { return term.Click(9, 4) }, want: "\x1b[<0;91;81M\x1b[<0;91;81m",
		},
		"double-click": {
			asked: cells, act: func(term *Term) error { return term.DoubleClick(0, 0) },
			want: "\x1b[<0;1;1M\x1b[<0;1;1m\x1b[<0;1;1M\x1b[<0;1;1m",
		},
		"drag": {
			asked: cells, act: func(term *Term) error { return term.Drag(2, 3, 79, 23) },
			want: "\x1b[<0;3;4M\x1b[<32;80;24M\x1b[<0;80;24m",
		},
		"wheel up":   {asked: cells, act: func(term *Term) error { return term.WheelUp(2, 3) }, want: "\x1b[<64;3;4M"},
		"wheel down": {asked: cells, act: func(term *Term) error { return term.WheelDown(2, 3) }, want: "\x1b[<65;3;4M"},
		"no mouse":   {asked: "", act: func(term *Term) error { return term.Click(9, 4) }, want: ""},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := sentTo(t, func(term *Term) {
				_, _ = term.emu.WriteString(tt.asked)

				assert.NoError(t, tt.act(term))
			})
			assert.Equal(t, tt.want, got)
		})
	}
}
