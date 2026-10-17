// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSlug covers a theme name turning into the ID an import gives it.
func TestSlug(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "gofi-dark-copy", Slug("gofi Dark copy"))
	assert.Equal(t, "rose-pine-moon", Slug("Rosé Pine Moon"))
	assert.Equal(t, fallbackID, Slug("!!"))
}

// TestTaken covers the IDs and names a new theme must not take: a theme's ID and its name in
// any case, a family's ID and name, and the Terminal theme's ID, while a free ID and name pass.
func TestTaken(t *testing.T) {
	t.Parallel()

	themes := builtins(t)

	// tests lists IDs and names and whether they are taken.
	tests := []struct {
		name  string
		id    string
		title string
		taken bool
	}{
		{"free", "dusk", "Dusk", false},
		{"theme id", "gofi-dark", "Dusk", true},
		{"theme name in any case", "dusk", "GOFI DARK", true},
		{"family id", "catppuccin", "Dusk", true},
		{"family name", "dusk", "Catppuccin", true},
		{"terminal id", TerminalID, "Dusk", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.taken, Taken(themes, tt.id, tt.title))
		})
	}
}

// TestIsBuiltin covers the generated themes and the Terminal theme being built in, and any other
// ID not.
func TestIsBuiltin(t *testing.T) {
	t.Parallel()

	assert.True(t, IsBuiltin("gofi-dark"))
	assert.True(t, IsBuiltin("rose-pine-moon"))
	assert.True(t, IsBuiltin(TerminalID))
	assert.False(t, IsBuiltin("gofi-dark-copy"))
	assert.False(t, IsBuiltin("gofi"))
}

// TestValue covers a token's color as a theme file gives it: a fixed color, an ANSI color and
// the terminal's default.
func TestValue(t *testing.T) {
	t.Parallel()

	dark, err := Resolve(builtins(t), "gofi-dark", Dark)
	require.NoError(t, err)
	assert.Equal(t, "#61E0EE", dark.Value(Accent))

	term := terminal()
	assert.Equal(t, "cyan", term.Value(Accent))
	assert.Equal(t, "default", term.Value(Background))
}

// TestShortfall covers a pair that falls short, with its ratio cut to a tenth and its least
// ratio as the policy gives it, and a pair with a color the terminal sets named alone.
func TestShortfall(t *testing.T) {
	t.Parallel()

	th := changed(t, "gofi-dark", map[Token]string{Accent: "#33464D", Text: "cyan"})

	assert.Equal(t, "accent on bg 1.8 < 4.5:1", Shortfall(th, Rule{FG: Accent, BG: Background, Min: dimMin}))
	assert.Equal(t, "text on bg", Shortfall(th, Rule{FG: Text, BG: Background, Min: textMin}))
	assert.Equal(t, []Rule{{FG: Accent, BG: Background, Min: dimMin}, {FG: AccentFg, BG: Accent, Min: dimMin}},
		Unmet(th), "the board's accent leaves the buttons' text hard to read too")
}
