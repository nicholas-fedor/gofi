// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBuiltinThemes covers the embedded theme set: its size, the gofi dark default first,
// the last theme, a known color and unique IDs.
func TestBuiltinThemes(t *testing.T) {
	t.Parallel()

	themes := builtins(t)
	require.Len(t, themes, 24)
	assert.Equal(t, "gofi-dark", themes[0].ID, "the logo palette is the default")
	assert.Equal(t, "gofi Dark", themes[0].Name)
	assert.Equal(t, Dark, themes[0].Appearance)
	assert.Equal(t, "one-light", themes[len(themes)-1].ID)
	assert.Equal(t, "#0E1416", Hex(themes[0].Color(Background)))

	seen := map[string]bool{}
	for _, th := range themes {
		assert.False(t, seen[th.ID], "duplicate %s", th.ID)
		seen[th.ID] = true
	}
}

// TestResolve covers Resolve picking the variant of a family for an appearance, keeping
// dark-only families dark, and rejecting an unknown name with ErrUnknownTheme.
func TestResolve(t *testing.T) {
	t.Parallel()

	themes := builtins(t)

	// tests lists family names, the requested appearance and the theme ID Resolve picks.
	tests := []struct {
		name       string
		want       string
		appearance Appearance
	}{
		{name: "gofi", appearance: Dark, want: "gofi-dark"},
		{name: "gofi", appearance: Light, want: "gofi-light"},
		{name: "catppuccin", appearance: Light, want: "catppuccin-latte"},
		// A dark-only family stays dark.
		{name: "nord", appearance: Light, want: "nord"},
		{name: "rose-pine-moon", appearance: Light, want: "rose-pine-moon"},
	}

	for _, tt := range tests {
		got, err := Resolve(themes, tt.name, tt.appearance)
		require.NoError(t, err, tt.name)
		assert.Equal(t, tt.want, got.ID, "%s %s", tt.name, tt.appearance)
	}

	_, err := Resolve(themes, "vaporwave", Dark)
	require.ErrorIs(t, err, ErrUnknownTheme)
}

// TestFamiliesReferenceBuiltins covers every family naming built-in themes of the right
// appearance for its dark and optional light variants.
func TestFamiliesReferenceBuiltins(t *testing.T) {
	t.Parallel()

	ids := map[string]Appearance{}
	for _, th := range builtins(t) {
		ids[th.ID] = th.Appearance
	}

	for _, family := range Families() {
		assert.Equal(t, Dark, ids[family.Dark], "%s dark variant", family.ID)

		if family.Light != "" {
			assert.Equal(t, Light, ids[family.Light], "%s light variant", family.ID)
		}
	}
}
