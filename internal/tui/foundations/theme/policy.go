// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"fmt"
	"image/color"
	"maps"
	"math"
	"slices"
)

// Rule is one pair of the design's contrast policy: a token drawn on another token, and the
// least contrast ratio between their colors.
type Rule struct {
	// FG is the token drawn.
	FG Token
	// BG is the token it is drawn on.
	BG Token
	// Min is the least ratio, such as 4.5 for 4.5:1.
	Min float64
}

// Adjustment is a token's color that Adjust changed to meet the contrast policy, with the
// lowest ratio the token's pairs had before and after.
type Adjustment struct {
	// Token is the token changed.
	Token Token
	// Before is the lowest ratio of the token's pairs before the change.
	Before float64
	// After is the lowest ratio of the token's pairs after it.
	After float64
	// From is the color before.
	From color.RGBA
	// To is the color after.
	To color.RGBA
}

// Contrast policy minimums, from the design's foundations board.
const (
	// textMin is the least ratio of primary text.
	textMin = 7
	// mutedMin is the least ratio of secondary text.
	mutedMin = 6
	// dimMin is the least ratio of tertiary text, accents and status colors.
	dimMin = 4.5
	// nonTextMin is the least ratio of borders and bars.
	nonTextMin = 3
	// selectionMin is the least ratio of the cursor row's fill on the background.
	selectionMin = 1.5
	// searchSteps is how many times Adjust halves the range to find the least change.
	searchSteps = 24
	// tenths turns a ratio into tenths for display.
	tenths = 10
	// halves splits a range in two.
	halves = 2
)

// policy returns the design's contrast policy:
//   - text, text-muted and text-dim on each of the backgrounds text is drawn on.
//   - the accents and status colors on the background.
//   - accent-fg on the accent, as the primary buttons and the chosen pills draw it.
//   - the cursor row's text on its fill.
//   - the focus border and the progress fill on the background.
//   - the cursor row's fill set apart from the background.
//
// Returns:
//   - []Rule: the pairs, with each fill's before the text drawn on it: accent's before
//     accent-fg's, and selection-bg's before selection-fg's.
func policy() []Rule {
	tiers := []Rule{
		{FG: Text, BG: "", Min: textMin},
		{FG: TextMuted, BG: "", Min: mutedMin},
		{FG: TextDim, BG: "", Min: dimMin},
	}
	textBGs := []Token{Background, Surface, SurfaceAlt}
	colors := []Token{Accent, AccentAlt, Playing, Success, Warning, Error}
	others := []Rule{
		// Black or white reaches 4.58:1 on any accent, so accent-fg can always meet the pair.
		{FG: AccentFg, BG: Accent, Min: dimMin},
		{FG: SelectionBg, BG: Background, Min: selectionMin},
		{FG: SelectionFg, BG: SelectionBg, Min: textMin},
		{FG: BorderFocus, BG: Background, Min: nonTextMin},
		{FG: ProgressFill, BG: Background, Min: nonTextMin},
	}

	rules := make([]Rule, 0, len(tiers)*len(textBGs)+len(colors)+len(others))

	for _, bg := range textBGs {
		for _, tier := range tiers {
			tier.BG = bg
			rules = append(rules, tier)
		}
	}

	for _, fg := range colors {
		rules = append(rules, Rule{FG: fg, BG: Background, Min: dimMin})
	}

	return append(rules, others...)
}

// Adjust returns a copy of t whose fixed colors meet the contrast policy. Each token with a pair
// below its least ratio moves the least it must until every one of its pairs passes, as the
// built-in themes' adjustments did. It moves toward white when it is lighter than its
// background, and toward black otherwise. When the cursor row's text cannot pass on its fill
// even so, the fill moves the least it must away from the text. Catppuccin Latte's fill moved
// that way. Pairs with a color the terminal sets are not checked. A pair that cannot be met
// keeps the extremes, which Unmet then reports.
//
// Parameters:
//   - t: the theme.
//
// Returns:
//   - *Theme: the adjusted copy, or a copy of the theme when every pair passes.
//   - [][Adjustment]: the changes, in policy order.
func Adjust(t *Theme) (*Theme, []Adjustment) {
	adjusted := &Theme{colors: maps.Clone(t.colors), ID: t.ID, Name: t.Name, Appearance: t.Appearance}

	var changes []Adjustment

	for _, tok := range ruleTokens() {
		rules := checkable(adjusted, tok)
		if len(rules) == 0 || adjusted.meets(rules) {
			continue
		}

		from, _ := adjusted.RGB(tok)
		before := adjusted.lowest(rules)
		target := extremeFor(adjusted, rules[0], from)

		adjusted.colors[tok] = Mix(from, target, adjusted.leastMix(rules, tok, from, target))

		to, _ := adjusted.RGB(tok)

		changes = append(changes, Adjustment{
			Token: tok, Before: before, After: adjusted.lowest(rules), From: from, To: to,
		})
	}

	changes = adjusted.moveFill(Rule{FG: SelectionFg, BG: SelectionBg, Min: textMin}, changes)

	return adjusted, changes
}

// Unmet returns the pairs of the contrast policy that t does not meet, leaving out pairs with a
// color the terminal sets.
//
// Parameters:
//   - t: the theme.
//
// Returns:
//   - []Rule: the pairs the theme does not meet, in policy order.
func Unmet(t *Theme) []Rule {
	var unmet []Rule

	for _, rule := range policy() {
		ratio, ok := t.ratio(rule)
		if ok && ratio < rule.Min {
			unmet = append(unmet, rule)
		}
	}

	return unmet
}

// String describes the change as the import dialog lists it, such as "text-dim 3.8 → 4.6:1".
// Each ratio is cut to one decimal. Rounding could show a pair below its least ratio as passing.
//
// Returns:
//   - string: the token and its lowest ratio before and after.
func (a Adjustment) String() string {
	return fmt.Sprintf("%s %.1f → %.1f:1", a.Token, floorTenth(a.Before), floorTenth(a.After))
}

// leastMix finds how little a token's color has to move toward white or black for each of the
// pairs to pass, as a fraction of the distance to that color. It finds the fraction by halving.
//
// Parameters:
//   - rules: the pairs that must pass.
//   - tok: the token that moves.
//   - from: its color.
//   - target: white or black.
//
// Returns:
//   - float64: the fraction, 1 when a pair fails even at the target.
func (t *Theme) leastMix(rules []Rule, tok Token, from, target color.RGBA) float64 {
	low, high := 0.0, 1.0

	for range searchSteps {
		middle := (low + high) / halves

		t.colors[tok] = Mix(from, target, middle)
		if t.meets(rules) {
			high = middle
		} else {
			low = middle
		}
	}

	return high
}

// lowest returns the lowest ratio of rules.
//
// Parameters:
//   - rules: pairs whose colors are fixed.
//
// Returns:
//   - float64: the lowest ratio.
func (t *Theme) lowest(rules []Rule) float64 {
	low := math.Inf(1)

	for _, rule := range rules {
		ratio, _ := t.ratio(rule)

		low = min(low, ratio)
	}

	return low
}

// meets reports whether every pair of rules passes with the colors as they are.
//
// Parameters:
//   - rules: the pairs, whose colors are fixed.
//
// Returns:
//   - bool: whether every pair passes.
func (t *Theme) meets(rules []Rule) bool {
	for _, rule := range rules {
		ratio, _ := t.ratio(rule)
		if ratio < rule.Min {
			return false
		}
	}

	return true
}

// moveFill moves a pair's background the least it must away from its text, when the text alone
// could not pass on it. It records the change with the pair's ratio before and after. It also
// records the text's change with the pair's ratio after.
//
// Parameters:
//   - rule: the pair.
//   - changes: the changes so far.
//
// Returns:
//   - [][Adjustment]: the changes, with the background's.
func (t *Theme) moveFill(rule Rule, changes []Adjustment) []Adjustment {
	before, ok := t.ratio(rule)
	if !ok || before >= rule.Min {
		return changes
	}

	from, _ := t.RGB(rule.BG)
	fg, _ := t.RGB(rule.FG)
	target := color.RGBA{R: 0, G: 0, B: 0, A: opaque}

	if Luminance(fg) < Luminance(from) {
		target = color.RGBA{R: channelMax, G: channelMax, B: channelMax, A: opaque}
	}

	t.colors[rule.BG] = Mix(from, target, t.leastMix([]Rule{rule}, rule.BG, from, target))

	after, _ := t.ratio(rule)
	to, _ := t.RGB(rule.BG)

	for i := range changes {
		if changes[i].Token == rule.FG {
			changes[i].After = after
		}
	}

	return append(changes, Adjustment{Token: rule.BG, Before: before, After: after, From: from, To: to})
}

// ratio returns a pair's contrast ratio.
//
// Parameters:
//   - rule: the pair.
//
// Returns:
//   - float64: the ratio.
//   - bool: false when either color is one the terminal sets.
func (t *Theme) ratio(rule Rule) (float64, bool) {
	fg, fgOK := t.RGB(rule.FG)
	bg, bgOK := t.RGB(rule.BG)

	if !fgOK || !bgOK {
		return 0, false
	}

	return contrast(fg, bg), true
}

// checkable returns the pairs that draw a token and have both colors fixed.
//
// Parameters:
//   - t: the theme.
//   - tok: the token.
//
// Returns:
//   - []Rule: the pairs.
func checkable(t *Theme, tok Token) []Rule {
	var rules []Rule

	for _, rule := range policy() {
		if _, ok := t.ratio(rule); ok && rule.FG == tok {
			rules = append(rules, rule)
		}
	}

	return rules
}

// extremeFor returns the color a token moves toward. It is white when the token is lighter than
// the background of its first pair, and black otherwise. Moving a lighter token lighter sets it
// further apart. When only the other one meets the pair, extremeFor returns that one instead, as
// for accent-fg on the wrong side of a mid-tone accent.
//
// Parameters:
//   - t: the theme.
//   - rule: the token's first pair.
//   - from: the token's color.
//
// Returns:
//   - [color.RGBA]: white or black.
func extremeFor(t *Theme, rule Rule, from color.RGBA) color.RGBA {
	bg, _ := t.RGB(rule.BG)
	white := color.RGBA{R: channelMax, G: channelMax, B: channelMax, A: opaque}
	black := color.RGBA{R: 0, G: 0, B: 0, A: opaque}

	toward, away := black, white
	if Luminance(from) >= Luminance(bg) {
		toward, away = white, black
	}

	if contrast(toward, bg) < rule.Min && contrast(away, bg) >= rule.Min {
		return away
	}

	return toward
}

// floorTenth cuts a ratio to one decimal.
//
// Parameters:
//   - ratio: the ratio.
//
// Returns:
//   - float64: the ratio, rounded down to a tenth.
func floorTenth(ratio float64) float64 {
	return math.Floor(ratio*tenths) / tenths
}

// Mix returns the color a fraction of the way from one color to another, channel by channel.
//
// Parameters:
//   - from: the color at 0.
//   - to: the color at 1.
//   - fraction: how far along, from 0 to 1.
//
// Returns:
//   - [color.RGBA]: the opaque color between them.
func Mix(from, to color.RGBA, fraction float64) color.RGBA {
	channel := func(a, b uint8) uint8 {
		return uint8(math.Round(float64(a) + (float64(b)-float64(a))*fraction))
	}

	return color.RGBA{R: channel(from.R, to.R), G: channel(from.G, to.G), B: channel(from.B, to.B), A: opaque}
}

// ruleTokens returns the tokens the contrast policy draws, each once and in policy order. A
// fill is then adjusted before the text drawn on it.
//
// Returns:
//   - []Token: the tokens.
func ruleTokens() []Token {
	var tokens []Token

	for _, rule := range policy() {
		if !slices.Contains(tokens, rule.FG) {
			tokens = append(tokens, rule.FG)
		}
	}

	return tokens
}
