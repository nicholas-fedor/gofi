// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package terminal

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
)

// TestContainsPanic covers the panic guard of Close. gofi exits 0 after bubbletea recovers a
// panic in the TUI. The text bubbletea prints is then the only sign of the panic.
func TestContainsPanic(t *testing.T) {
	t.Parallel()

	// tests lists terminal output, raw as gofi writes it, and whether it holds a panic.
	tests := []struct {
		name   string
		output string
		want   bool
	}{
		{
			name:   "bubbletea recovered a panic",
			output: "\x1b[?1049lCaught panic:\r\n\r\nboom\r\n\r\nRestoring terminal...\r\n\r\ngoroutine 1 [running]:",
			want:   true,
		},
		{name: "runtime panic", output: "panic: runtime error: index out of range [3]", want: true},
		{name: "run error", output: "gofi: run tui: program experienced a panic", want: true},
		{name: "clean exit", output: "\x1b[?1049h gofi › Albums\x1b[?1049l", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, containsPanic(ansi.Strip(tt.output)))
		})
	}
}
