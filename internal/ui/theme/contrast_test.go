// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"image/color"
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

// TestBuiltinThemesMeetContrastPolicy covers every built-in theme with fixed colors meeting
// each minimum ratio in the design's contrast policy. The Terminal theme is exempt, because the
// terminal sets its colors, and TestTerminalPairsStayReadable checks it instead.
func TestBuiltinThemesMeetContrastPolicy(t *testing.T) {
	t.Parallel()

	for _, th := range builtins(t) {
		if th.ID == TerminalID {
			continue
		}

		for _, rule := range policy() {
			fg, bg := fixed(t, th, rule.fg), fixed(t, th, rule.bg)
			ratio := Contrast(fg, bg)
			assert.GreaterOrEqual(t, ratio, rule.minRatio,
				"%s: %s on %s is %.2f:1", th.ID, rule.fg, rule.bg, ratio)
		}
	}
}

// TestContrast covers Contrast against known WCAG ratios: black on white, its symmetry,
// equal colors and the classic AA gray.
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

// fixed returns the fixed color of tok in th, failing the test when tok takes a color of the
// terminal.
//
// Parameters:
//   - t: the test.
//   - th: the theme.
//   - tok: the token.
//
// Returns:
//   - color.RGBA: the fixed color.
func fixed(t *testing.T, th *Theme, tok Token) color.RGBA {
	t.Helper()

	rgb, ok := th.RGB(tok)
	require.True(t, ok, "%s: %s has a fixed color", th.ID, tok)

	return rgb
}
