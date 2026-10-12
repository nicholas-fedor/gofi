// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package graphics

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestParseMode covers every ui.cover_art value, and a value gofi does not know reading as auto
// so a setting written by a newer gofi still draws covers.
func TestParseMode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		text string
		want Mode
	}{
		{text: "auto", want: Auto},
		{text: "kitty", want: ForceKitty},
		{text: "sixel", want: ForceSixel},
		{text: "blocks", want: ForceBlocks},
		{text: "iterm2", want: Auto},
		{text: "", want: Auto},
	}

	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, ParseMode(tt.text))
		})
	}
}

// TestModeString covers each mode reading back as the setting value it parses from.
func TestModeString(t *testing.T) {
	t.Parallel()

	for _, mode := range []Mode{Auto, ForceKitty, ForceSixel, ForceBlocks} {
		assert.Equal(t, mode, ParseMode(mode.String()))
	}

	assert.Equal(t, "auto", Mode(0).String())
}

// TestProtocolString covers each protocol's name, and the zero protocol naming blocks, which it
// draws as.
func TestProtocolString(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "kitty", Kitty.String())
	assert.Equal(t, "sixel", Sixel.String())
	assert.Equal(t, "blocks", Blocks.String())
	assert.Equal(t, "blocks", Protocol(0).String())
}
