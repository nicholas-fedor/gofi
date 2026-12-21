// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestModes covers the appearance choice's order.
func TestModes(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{ModeAuto, ModeDark, ModeLight}, Modes())
}

// TestFamilyOf covers finding the family of a dark and a light variant, and none for a theme
// outside every family.
func TestFamilyOf(t *testing.T) {
	t.Parallel()

	family, ok := FamilyOf("rose-pine-dawn")
	require.True(t, ok)
	assert.Equal(t, "rose-pine", family.ID)

	family, ok = FamilyOf("kanagawa-wave")
	require.True(t, ok)
	assert.Equal(t, "kanagawa", family.ID)

	_, ok = FamilyOf("rose-pine-moon")
	assert.False(t, ok)
}

// TestWith covers a theme taking the place of the theme of its ID, a new theme going to the end,
// and the themes given staying as they were.
func TestWith(t *testing.T) {
	t.Parallel()

	themes := builtins(t)[:2]
	second := themes[1]
	changed := &Theme{colors: nil, ID: second.ID, Name: "changed", Appearance: Dark}
	added := &Theme{colors: nil, ID: "added", Name: "added", Appearance: Dark}

	assert.Equal(t, []*Theme{themes[0], changed}, With(themes, changed))
	assert.Same(t, second, themes[1], "the themes given stay as they were")

	assert.Equal(t, []*Theme{themes[0], themes[1], added}, With(themes, added))
}

// TestResolverResolve covers a pick resolving as the TUI's repaint does. A family resolves to its
// variant for the effective appearance, a theme ID to that theme, and an unknown name to the gofi
// family.
func TestResolverResolve(t *testing.T) {
	t.Parallel()

	builtin := builtins(t)

	// tests lists picks, the terminal's appearance, and the theme each paints with.
	tests := []struct {
		name     string
		pick     Pick
		detected Appearance
		want     string
	}{
		{"auto on a dark terminal", Pick{Name: "catppuccin", Mode: ModeAuto}, Dark, "catppuccin-mocha"},
		{"auto on a light terminal", Pick{Name: "catppuccin", Mode: ModeAuto}, Light, "catppuccin-latte"},
		{"forced dark", Pick{Name: "gofi", Mode: ModeDark}, Light, "gofi-dark"},
		{"forced light", Pick{Name: "gofi", Mode: ModeLight}, Dark, "gofi-light"},
		{"family without a light variant", Pick{Name: "nord", Mode: ModeLight}, Dark, "nord"},
		{"single theme", Pick{Name: "tokyo-night-storm", Mode: ModeLight}, Light, "tokyo-night-storm"},
		{"unknown name", Pick{Name: "missing", Mode: ModeLight}, Dark, "gofi-light"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			resolver := Resolver{Themes: builtin, Detected: tt.detected}

			got, ok := resolver.Resolve(tt.pick)
			require.True(t, ok)
			assert.Equal(t, tt.want, got.ID)
		})
	}

	_, ok := (&Resolver{Themes: nil, Detected: Dark}).Resolve(Pick{Name: "gofi", Mode: ModeAuto})
	assert.False(t, ok, "no themes resolve nothing")
}

// TestResolverPickFor covers a variant of a family picked by the family. It is picked under the
// chosen appearance when the family paints with the variant under it, and under the variant's own
// appearance otherwise. Any other theme is picked by its ID.
func TestResolverPickFor(t *testing.T) {
	t.Parallel()

	builtin := builtins(t)

	byID := make(map[string]*Theme, len(builtin))
	for _, each := range builtin {
		byID[each.ID] = each
	}

	// tests lists themes, the appearance they are picked under on a dark terminal, and the pick.
	tests := []struct {
		name string
		id   string
		mode string
		want Pick
	}{
		{"dark variant on auto", "gofi-dark", ModeAuto, Pick{Name: "gofi", Mode: ModeAuto}},
		{"light variant on auto", "gofi-light", ModeAuto, Pick{Name: "gofi", Mode: ModeLight}},
		{"light variant forced light", "gofi-light", ModeLight, Pick{Name: "gofi", Mode: ModeLight}},
		{"dark variant forced light", "gruvbox-dark", ModeLight, Pick{Name: "gruvbox", Mode: ModeDark}},
		{"dark variant named as its family", "tokyo-night", ModeLight, Pick{Name: "tokyo-night", Mode: ModeDark}},
		{"dark only family", "dracula", ModeLight, Pick{Name: "dracula", Mode: ModeLight}},
		{"theme in no family", "catppuccin-frappe", ModeDark, Pick{Name: "catppuccin-frappe", Mode: ModeDark}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			resolver := Resolver{Themes: builtin, Detected: Dark}

			assert.Equal(t, tt.want, resolver.PickFor(byID[tt.id], tt.mode))
		})
	}
}

// TestResolverPickForRoundTrips covers each built-in theme picked under each appearance on a dark
// and a light terminal, each of which paints with that same theme.
func TestResolverPickForRoundTrips(t *testing.T) {
	t.Parallel()

	builtin := builtins(t)

	// conditions lists the chosen appearance and the terminal's appearance.
	conditions := []struct {
		name     string
		mode     string
		detected Appearance
	}{
		{"auto on a dark terminal", ModeAuto, Dark},
		{"auto on a light terminal", ModeAuto, Light},
		{"dark on a light terminal", ModeDark, Light},
		{"light on a dark terminal", ModeLight, Dark},
	}

	for _, tt := range conditions {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			resolver := Resolver{Themes: builtin, Detected: tt.detected}

			for _, each := range builtin {
				pick := resolver.PickFor(each, tt.mode)

				got, ok := resolver.Resolve(pick)
				require.True(t, ok)
				assert.Equal(t, each.ID, got.ID, "pick %+v", pick)
			}
		})
	}
}
