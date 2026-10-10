// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
)

// TestThemeResolverResolve covers a pick resolving as the model's repaint does: a family to its
// variant for the effective appearance, a theme ID to that theme, and an unknown name to the
// gofi family.
func TestThemeResolverResolve(t *testing.T) {
	t.Parallel()

	builtin, err := theme.Builtin()
	require.NoError(t, err)

	// tests lists picks, the terminal's appearance and the theme each paints with.
	tests := []struct {
		name     string
		pick     themePick
		detected theme.Appearance
		want     string
	}{
		{"auto on a dark terminal", themePick{name: "catppuccin", mode: appearanceAuto}, theme.Dark, "catppuccin-mocha"},
		{"auto on a light terminal", themePick{name: "catppuccin", mode: appearanceAuto}, theme.Light, "catppuccin-latte"},
		{"forced dark", themePick{name: "gofi", mode: appearanceDark}, theme.Light, "gofi-dark"},
		{"forced light", themePick{name: "gofi", mode: appearanceLight}, theme.Dark, "gofi-light"},
		{"family without a light variant", themePick{name: "nord", mode: appearanceLight}, theme.Dark, "nord"},
		{"single theme", themePick{name: "tokyo-night-storm", mode: appearanceLight}, theme.Light, "tokyo-night-storm"},
		{"unknown name", themePick{name: "missing", mode: appearanceLight}, theme.Dark, "gofi-light"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			resolver := themeResolver{themes: builtin, detected: tt.detected}

			got, ok := resolver.resolve(tt.pick)
			require.True(t, ok)
			assert.Equal(t, tt.want, got.ID)
		})
	}

	_, ok := (&themeResolver{themes: nil, detected: theme.Dark}).resolve(themePick{name: "gofi", mode: appearanceAuto})
	assert.False(t, ok, "no themes resolve nothing")
}

// TestThemeResolverPickFor covers a variant of a family picked by the family, under the chosen
// appearance when the family paints with the variant under it and under the variant's own
// appearance otherwise, and any other theme picked by its ID.
func TestThemeResolverPickFor(t *testing.T) {
	t.Parallel()

	builtin, err := theme.Builtin()
	require.NoError(t, err)

	byID := make(map[string]*theme.Theme, len(builtin))
	for _, each := range builtin {
		byID[each.ID] = each
	}

	// tests lists themes, the appearance they are picked under on a dark terminal and the pick.
	tests := []struct {
		name string
		id   string
		mode string
		want themePick
	}{
		{"dark variant on auto", "gofi-dark", appearanceAuto, themePick{name: "gofi", mode: appearanceAuto}},
		{"light variant on auto", "gofi-light", appearanceAuto, themePick{name: "gofi", mode: appearanceLight}},
		{"light variant forced light", "gofi-light", appearanceLight, themePick{name: "gofi", mode: appearanceLight}},
		{"dark variant forced light", "gruvbox-dark", appearanceLight, themePick{name: "gruvbox", mode: appearanceDark}},
		{
			"dark variant named as its family", "tokyo-night", appearanceLight,
			themePick{name: "tokyo-night", mode: appearanceDark},
		},
		{"dark only family", "dracula", appearanceLight, themePick{name: "dracula", mode: appearanceLight}},
		{
			"theme in no family", "catppuccin-frappe", appearanceDark,
			themePick{name: "catppuccin-frappe", mode: appearanceDark},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			resolver := themeResolver{themes: builtin, detected: theme.Dark}

			assert.Equal(t, tt.want, resolver.pickFor(byID[tt.id], tt.mode))
		})
	}
}

// TestThemeResolverPickForRoundTrips covers every built-in theme, picked under each appearance
// on a dark and a light terminal, painting with that same theme.
func TestThemeResolverPickForRoundTrips(t *testing.T) {
	t.Parallel()

	builtin, err := theme.Builtin()
	require.NoError(t, err)

	// conditions lists the chosen appearance and the terminal's appearance.
	conditions := []struct {
		name     string
		mode     string
		detected theme.Appearance
	}{
		{"auto on a dark terminal", appearanceAuto, theme.Dark},
		{"auto on a light terminal", appearanceAuto, theme.Light},
		{"dark on a light terminal", appearanceDark, theme.Light},
		{"light on a dark terminal", appearanceLight, theme.Dark},
	}

	for _, tt := range conditions {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			resolver := themeResolver{themes: builtin, detected: tt.detected}

			for _, each := range builtin {
				pick := resolver.pickFor(each, tt.mode)

				got, ok := resolver.resolve(pick)
				require.True(t, ok)
				assert.Equal(t, each.ID, got.ID, "pick %+v", pick)
			}
		})
	}
}

// TestFamilyOf covers finding the family of a dark and a light variant, and none for a theme
// outside every family.
func TestFamilyOf(t *testing.T) {
	t.Parallel()

	family, ok := familyOf("rose-pine-dawn")
	require.True(t, ok)
	assert.Equal(t, "rose-pine", family.ID)

	family, ok = familyOf("kanagawa-wave")
	require.True(t, ok)
	assert.Equal(t, "kanagawa", family.ID)

	_, ok = familyOf("rose-pine-moon")
	assert.False(t, ok)
}

// TestSavePick covers both settings being written, and a failed write wrapped with its cause.
func TestSavePick(t *testing.T) {
	t.Parallel()

	store := &fakeSettingSetter{err: nil, writes: nil}

	require.NoError(t, savePick(t.Context(), store, themePick{name: "nord", mode: appearanceDark}))
	assert.Equal(t, []string{"ui.theme=nord", "ui.appearance=dark"}, store.writes)

	failed := errors.New("database is locked")
	store = &fakeSettingSetter{err: failed, writes: nil}

	err := savePick(t.Context(), store, themePick{name: "nord", mode: appearanceDark})
	require.ErrorIs(t, err, failed)
	assert.Contains(t, err.Error(), "keep theme")
	assert.Len(t, store.writes, 2, "a failed theme write still writes the appearance")
}
