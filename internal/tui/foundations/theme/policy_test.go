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

// TestPolicy covers the policy's 20 pairs: the three tiers of text on each of three backgrounds,
// six colors on the background and five other pairs. The slice is made to hold them exactly.
func TestPolicy(t *testing.T) {
	t.Parallel()

	rules := policy()
	assert.Len(t, rules, 20)
	assert.Equal(t, len(rules), cap(rules), "the slice is sized for the rules")
}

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

// TestAdjust covers a dark theme whose dim text and error color are below their least ratios.
// Each moves toward white only as far as it takes for every pair to pass. The original is left
// as it was. A theme that meets the policy is left alone.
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
		assert.Greater(t, Luminance(change.To), Luminance(change.From), "%s moves toward white", change.Token)
		assert.GreaterOrEqual(t, change.After, float64(dimMin))
		assert.Less(t, change.After, dimMin+0.1, "%s moves the least it must", change.Token)
	}

	same, none := Adjust(changed(t, "gofi-dark", nil))
	assert.Empty(t, none)
	assert.Empty(t, Unmet(same))
}

// TestAdjustLight covers a light theme's text moving toward black. A pair that even black
// cannot meet keeps the extreme, which Unmet reports.
func TestAdjustLight(t *testing.T) {
	t.Parallel()

	light := changed(t, "gofi-light", map[Token]string{Text: "#9A9A9A"})

	adjusted, changes := Adjust(light)
	require.NotEmpty(t, changes)
	assert.Less(t, Luminance(changes[0].To), Luminance(changes[0].From))
	assert.Empty(t, Unmet(adjusted))

	gray := changed(t, "gofi-dark", map[Token]string{Background: "#777777", Surface: "#777777", SurfaceAlt: "#777777"})

	stuck, _ := Adjust(gray)
	assert.Contains(t, Unmet(stuck), Rule{FG: Text, BG: Background, Min: textMin})
}

// TestAdjustAccentFg covers accent-fg on the accent, as the primary buttons draw it. A text color
// as light as the accent moves to the extreme that meets the pair. That is black here, though
// the text is not darker than the accent.
func TestAdjustAccentFg(t *testing.T) {
	t.Parallel()

	same := changed(t, "gofi-dark", map[Token]string{AccentFg: "#61E0EE"})
	assert.Equal(t, []Rule{{FG: AccentFg, BG: Accent, Min: dimMin}}, Unmet(same))

	adjusted, changes := Adjust(same)
	require.Len(t, changes, 1)
	assert.Equal(t, AccentFg, changes[0].Token)
	assert.Less(t, Luminance(changes[0].To), Luminance(changes[0].From), "accent-fg moves toward black")
	assert.Empty(t, Unmet(adjusted))
}

// TestExtremeFor covers the extreme a token moves toward, either way round:
//   - the one on its own side of the pair's background while that one meets the pair.
//   - the other one when only the other meets it.
//   - its own side when neither meets it, which Unmet then reports.
func TestExtremeFor(t *testing.T) {
	t.Parallel()

	white := color.RGBA{R: channelMax, G: channelMax, B: channelMax, A: opaque}
	black := color.RGBA{R: 0, G: 0, B: 0, A: opaque}
	fgOnAccent := Rule{FG: AccentFg, BG: Accent, Min: dimMin}
	textOnBg := Rule{FG: Text, BG: Background, Min: textMin}

	tests := []struct {
		rule    Rule
		name    string
		changes map[Token]string
		from    string
		want    color.RGBA
	}{
		{
			name: "lighter toward white", rule: fgOnAccent, changes: map[Token]string{Accent: "#202020"},
			from: "#808080", want: white,
		},
		{
			name: "lighter flips to black", rule: fgOnAccent, changes: map[Token]string{Accent: "#61E0EE"},
			from: "#FFFFFF", want: black,
		},
		{
			name: "darker flips to white", rule: fgOnAccent, changes: map[Token]string{Accent: "#707070"},
			from: "#606060", want: white,
		},
		{
			name: "neither meets", rule: textOnBg, changes: map[Token]string{Background: "#777777"},
			from: "#888888", want: white,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			from, err := ParseHex(tt.from)
			require.NoError(t, err)

			assert.Equal(t, tt.want, extremeFor(changed(t, "gofi-dark", tt.changes), tt.rule, from))
		})
	}
}

// TestAdjustTerminal covers a theme in the terminal's own colors, whose pairs are not checked.
func TestAdjustTerminal(t *testing.T) {
	t.Parallel()

	adjusted, changes := Adjust(Terminal())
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

	assert.Equal(t, black, Mix(black, white, 0))
	assert.Equal(t, white, Mix(black, white, 1))
	assert.Equal(t, color.RGBA{R: 128, G: 128, B: 128, A: opaque}, Mix(black, white, 0.5))
}

// TestAdjustFill covers the cursor row's text that cannot pass on its fill even as white. The
// fill then moves away from it the least it must. Both changes are listed, the text's with the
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
	assert.Less(t, Luminance(changes[1].To), Luminance(changes[1].From), "the fill darkens under light text")
	assert.Empty(t, Unmet(adjusted))
}
