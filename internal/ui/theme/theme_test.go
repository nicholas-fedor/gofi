// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"image/color"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// contrastRule is one pair of the design's contrast policy.
type contrastRule struct {
	fg, bg   Token
	minRatio float64
}

// policy is the contrast policy from docs/design/screens/00-foundations-layout-spec.png.
func policy() []contrastRule {
	var rules []contrastRule

	for _, bg := range []Token{Background, Surface, SurfaceAlt} {
		rules = append(rules,
			contrastRule{fg: Text, bg: bg, minRatio: 7},
			contrastRule{fg: TextMuted, bg: bg, minRatio: 6},
			contrastRule{fg: TextDim, bg: bg, minRatio: 4.5},
		)
	}

	for _, fg := range []Token{Accent, AccentAlt, Playing, Success, Warning, Error} {
		rules = append(rules, contrastRule{fg: fg, bg: Background, minRatio: 4.5})
	}

	return append(rules,
		contrastRule{fg: SelectionFg, bg: SelectionBg, minRatio: 7},
		contrastRule{fg: BorderFocus, bg: Background, minRatio: 3},
		contrastRule{fg: ProgressFill, bg: Background, minRatio: 3},
		contrastRule{fg: SelectionBg, bg: Background, minRatio: 1.5},
	)
}

func builtins(t *testing.T) []*Theme {
	t.Helper()

	themes, err := Builtin()
	require.NoError(t, err)

	return themes
}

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

func TestBuiltinThemesMeetContrastPolicy(t *testing.T) {
	t.Parallel()

	for _, th := range builtins(t) {
		for _, rule := range policy() {
			ratio := Contrast(th.Color(rule.fg), th.Color(rule.bg))
			assert.GreaterOrEqual(t, ratio, rule.minRatio,
				"%s: %s on %s is %.2f:1", th.ID, rule.fg, rule.bg, ratio)
		}
	}
}

func TestContrast(t *testing.T) {
	t.Parallel()

	black := color.RGBA{A: 0xFF}
	white := color.RGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}

	assert.InDelta(t, 21.0, Contrast(black, white), 1e-9)
	assert.InDelta(t, 21.0, Contrast(white, black), 1e-9, "order does not matter")
	assert.InDelta(t, 1.0, Contrast(white, white), 1e-9)

	gray, err := ParseHex("#767676")
	require.NoError(t, err)
	assert.InDelta(t, 4.54, Contrast(gray, white), 0.01, "the classic AA gray")
}

func TestEncodeParseRoundTrip(t *testing.T) {
	t.Parallel()

	for _, th := range builtins(t) {
		parsed, err := Parse(th.ID, th.Encode())
		require.NoError(t, err, th.ID)
		assert.Equal(t, th, parsed, th.ID)
	}
}

func TestParseErrors(t *testing.T) {
	t.Parallel()

	valid := string(builtins(t)[0].Encode())

	tests := map[string]string{
		"not toml":       "name = = x",
		"bad appearance": strings.Replace(valid, `appearance = "dark"`, `appearance = "dim"`, 1),
		"missing token":  strings.Replace(valid, "bg = \"#0E1416\"\n", "", 1),
		"short hex":      strings.Replace(valid, `bg = "#0E1416"`, `bg = "#0E1"`, 1),
		"no hash":        strings.Replace(valid, `bg = "#0E1416"`, `bg = "00E1416"`, 1),
		"not hex":        strings.Replace(valid, `bg = "#0E1416"`, `bg = "#0E14ZZ"`, 1),
		"unknown token":  valid + "sparkle = \"#FFFFFF\"\n",
	}

	for name, doc := range tests {
		_, err := Parse("broken", []byte(doc))
		require.ErrorIs(t, err, ErrInvalidTheme, name)
	}
}

func TestResolve(t *testing.T) {
	t.Parallel()

	themes := builtins(t)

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

func TestAppearance(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "dark", Dark.String())
	assert.Equal(t, "light", Light.String())
	assert.Equal(t, "unknown", Appearance(0).String())

	_, err := ParseAppearance("dim")
	require.ErrorIs(t, err, ErrInvalidTheme)
}
