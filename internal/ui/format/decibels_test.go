// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package format

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestDecibels covers a gain written to one decimal place with the board's minus sign, a plus
// sign above zero, and no sign for a gain that rounds to zero.
func TestDecibels(t *testing.T) {
	t.Parallel()

	// tests lists each gain with the text it reads.
	tests := []struct {
		name string
		want string
		db   float64
	}{
		{name: "below zero", db: -7.1, want: "−7.1 dB"},
		{name: "rounded", db: -12.06, want: "−12.1 dB"},
		{name: "above zero", db: 3.25, want: "+3.3 dB"},
		{name: "just above zero", db: 0.04, want: "0.0 dB"},
		{name: "just below zero", db: -0.04, want: "0.0 dB"},
		{name: "zero", db: 0, want: "0.0 dB"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, Decibels(tt.db))
		})
	}
}
