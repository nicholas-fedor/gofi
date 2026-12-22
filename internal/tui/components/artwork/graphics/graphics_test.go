// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package graphics

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestParseMode covers each ui.cover_art value. A value gofi does not know reads as auto, so a
// setting written by a newer gofi still draws covers.
func TestParseMode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		text string
		want Mode
	}{
		{text: "auto", want: Auto},
		{text: "kitty", want: forceKitty},
		{text: "sixel", want: forceSixel},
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

	for _, mode := range []Mode{Auto, forceKitty, forceSixel, ForceBlocks} {
		assert.Equal(t, mode, ParseMode(mode.String()))
	}

	assert.Equal(t, "auto", Mode(0).String())
}

// TestProtocolString covers each protocol's name. The zero protocol has the name of blocks and
// draws with them.
func TestProtocolString(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "kitty", Kitty.String())
	assert.Equal(t, "sixel", Sixel.String())
	assert.Equal(t, "iterm2", ITerm2.String())
	assert.Equal(t, "blocks", Blocks.String())
	assert.Equal(t, "blocks", Protocol(0).String())
}

// TestProtocolKinds covers which protocols paint over the frame and which draw at the terminal's
// pixel resolution.
func TestProtocolKinds(t *testing.T) {
	t.Parallel()

	for protocol, want := range map[Protocol]struct{ painted, pixels bool }{
		0:      {painted: false, pixels: false},
		Blocks: {painted: false, pixels: false},
		Kitty:  {painted: false, pixels: true},
		Sixel:  {painted: true, pixels: true},
		ITerm2: {painted: true, pixels: true},
	} {
		assert.Equal(t, want.painted, protocol.Painted(), "%d", protocol)
		assert.Equal(t, want.pixels, protocol.Pixels(), "%d", protocol)
	}
}
