// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package terminal

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestMouseSequence covers the SGR bytes sent for each mouse event, which count cells from 1.
func TestMouseSequence(t *testing.T) {
	t.Parallel()

	// tests lists each event with the bytes an xterm sends for it.
	tests := []struct {
		want   string
		button int
		x, y   int
		final  byte
	}{
		{button: sgrLeft, x: 0, y: 0, final: 'M', want: "\x1b[<0;1;1M"},
		{button: sgrLeft, x: 9, y: 4, final: 'm', want: "\x1b[<0;10;5m"},
		{button: sgrLeft + sgrMotion, x: 119, y: 35, final: 'M', want: "\x1b[<32;120;36M"},
		{button: sgrWheelUp, x: 2, y: 3, final: 'M', want: "\x1b[<64;3;4M"},
		{button: sgrWheelDown, x: 2, y: 3, final: 'M', want: "\x1b[<65;3;4M"},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.want, mouseSequence(tt.button, tt.x, tt.y, tt.final))
	}
}
