// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"image/color"
	"maps"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// changed returns a copy of the built-in theme id with some token colors changed.
//
// Parameters:
//   - t: the test.
//   - id: the built-in theme.
//   - changes: the new colors, as "#RRGGBB", by token.
//
// Returns:
//   - *Theme: the theme.
func changed(t *testing.T, id string, changes map[Token]string) *Theme {
	t.Helper()

	base, err := Resolve(builtins(t), id, Dark)
	require.NoError(t, err)

	colors := make(map[Token]string, len(Tokens()))
	for _, tok := range Tokens() {
		colors[tok] = formatColor(base.Color(tok))
	}

	maps.Copy(colors, changes)

	th, err := New("changed", "Changed", base.Appearance, colors)
	require.NoError(t, err)

	return th
}

// TestAdjust covers a dark theme whose dim text and error fall short moving each the least
// toward white, just far enough that every pair passes, the original left as it was, and a
// theme that meets the policy left alone.
func TestAdjust(t *testing.T) {
	t.Parallel()

	dim := changed(t, "gofi-dark", map[Token]string{TextDim: "#4A5A60", Error: "#A04048"})

	adjusted, changes := Adjust(dim)
	require.Len(t, changes, 2)
	assert.Equal(t, TextDim, changes[0].Token)
	assert.Equal(t, Error, changes[1].Token)
	assert.Empty(t, Unmet(adjusted))
	assert.NotEmpty(t, Unmet(dim), "the original keeps its colors")

	for _, change := range changes {
		assert.Less(t, change.Before, change.After)
		assert.Greater(t, luminance(change.To), luminance(change.From), "%s moves toward white", change.Token)
		assert.GreaterOrEqual(t, change.After, float64(dimMin))
		assert.Less(t, change.After, dimMin+0.1, "%s moves the least it must", change.Token)
	}

	same, none := Adjust(changed(t, "gofi-dark", nil))
	assert.Empty(t, none)
	assert.Empty(t, Unmet(same))
}

// TestAdjustLight covers a light theme's text moving toward black, and a pair that even black
// cannot meet keeping the extreme, which Unmet reports.
func TestAdjustLight(t *testing.T) {
	t.Parallel()

	light := changed(t, "gofi-light", map[Token]string{Text: "#9A9A9A"})

	adjusted, changes := Adjust(light)
	require.NotEmpty(t, changes)
	assert.Less(t, luminance(changes[0].To), luminance(changes[0].From))
	assert.Empty(t, Unmet(adjusted))

	gray := changed(t, "gofi-dark", map[Token]string{Background: "#777777", Surface: "#777777", SurfaceAlt: "#777777"})

	stuck, _ := Adjust(gray)
	assert.Contains(t, Unmet(stuck), Rule{FG: Text, BG: Background, Min: textMin})
}

// TestAdjustTerminal covers a theme in the terminal's own colors, whose pairs are not checked.
func TestAdjustTerminal(t *testing.T) {
	t.Parallel()

	adjusted, changes := Adjust(terminal())
	assert.Empty(t, changes)
	assert.Empty(t, Unmet(adjusted))
}

// TestAdjustmentString covers each ratio cut to one decimal, so 4.49 reads 4.4.
func TestAdjustmentString(t *testing.T) {
	t.Parallel()

	change := Adjustment{Token: TextDim, Before: 4.49, After: 4.61, From: color.RGBA{}, To: color.RGBA{}}
	assert.Equal(t, "text-dim 4.4 → 4.6:1", change.String())
}

// TestMix covers the ends and the middle of a mix.
func TestMix(t *testing.T) {
	t.Parallel()

	black, white := color.RGBA{A: opaque}, color.RGBA{R: 255, G: 255, B: 255, A: opaque}

	assert.Equal(t, black, mix(black, white, 0))
	assert.Equal(t, white, mix(black, white, 1))
	assert.Equal(t, color.RGBA{R: 128, G: 128, B: 128, A: opaque}, mix(black, white, 0.5))
}

// TestAdjustFill covers the cursor row's text that cannot pass on its fill even as white, the
// fill then moving away from it the least it must, both changes listed, the text's with the
// pair's ratio after the fill moved.
func TestAdjustFill(t *testing.T) {
	t.Parallel()

	gray := changed(t, "gofi-dark", map[Token]string{SelectionBg: "#6E6A86", SelectionFg: "#E0DEF4"})

	adjusted, changes := Adjust(gray)
	require.Len(t, changes, 2)
	assert.Equal(t, SelectionFg, changes[0].Token)
	assert.Equal(t, SelectionBg, changes[1].Token)
	assert.InDelta(t, changes[1].After, changes[0].After, 1e-9)
	assert.GreaterOrEqual(t, changes[1].After, float64(textMin))
	assert.Less(t, luminance(changes[1].To), luminance(changes[1].From), "the fill darkens under light text")
	assert.Empty(t, Unmet(adjusted))
}
