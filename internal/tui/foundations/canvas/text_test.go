// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package canvas

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestFitAndWidth covers Fit truncating with an ellipsis and Width counting the columns of the display.
// It also covers the canvas dimensions, with negative sizes clamped to zero.
func TestFitAndWidth(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "Massi…", Fit("Massive Attack", 6))
	assert.Equal(t, "Air", Fit("Air", 6))
	assert.Empty(t, Fit("Air", 0))
	assert.Equal(t, "…", Fit("夜に", 2))
	assert.Equal(t, "a…", Fit("a1\ufe0f\u20e3 b", 3), "a keycap emoji is two cells wide")
	assert.Equal(t, 4, Width("夜に"))
	assert.Equal(t, 8, New(8, 3, Style{}).Width())
	assert.Equal(t, 3, New(8, 3, Style{}).Height())
	assert.Equal(t, 0, New(-1, -1, Style{}).Width())
}

// TestFitTail covers FitTail:
//   - text that fits is returned unchanged.
//   - text that is too wide keeps its end behind an ellipsis.
//   - a wide grapheme the cut goes through is dropped.
func TestFitTail(t *testing.T) {
	t.Parallel()

	// tests lists each text and width with the text FitTail keeps.
	tests := []struct {
		// name names the case.
		name string
		// text is the text to fit.
		text string
		// want is the fitted text.
		want string
		// width is how many cells the text may take.
		width int
	}{
		{name: "fits", text: "boards", want: "boards", width: 6},
		{name: "cut", text: "boards of canada", want: "…canada", width: 7},
		{name: "wide graphemes", text: "夜に駆ける", want: "…ける", width: 5},
		{name: "cut through a wide grapheme", text: "夜に駆ける", want: "…ける", width: 6},
		{name: "room for the ellipsis alone", text: "夜に", want: "…", width: 2},
		{name: "no room", text: "boards", want: "", width: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := FitTail(tt.text, tt.width)

			assert.Equal(t, tt.want, got)
			assert.LessOrEqual(t, Width(got), tt.width)
		})
	}
}

// TestWrap covers lines broken between words, a word or a run of hyphens longer than a line broken
// inside it, wide characters counted by their cells, empty text, and a width with no room.
func TestWrap(t *testing.T) {
	t.Parallel()

	// tests lists each text and width with the lines it wraps to.
	tests := []struct {
		// name names the case.
		name string
		// text is what is wrapped.
		text string
		// want are the lines.
		want []string
		// width is the most cells a line takes.
		width int
	}{
		{name: "fits", text: "under the pale lamp", width: 30, want: []string{"under the pale lamp"}},
		{name: "between words", text: "under the pale lamp", width: 10, want: []string{"under the", "pale lamp"}},
		{name: "long word", text: "wonderwonderwonder", width: 8, want: []string{"wonderwo", "nderwond", "er"}},
		{name: "hyphens", text: "one ---------- two", width: 8, want: []string{"one ----", "------", "two"}},
		{name: "keycap emoji", text: "ab1\ufe0f\u20e3", width: 2, want: []string{"ab", "1\ufe0f\u20e3"}},
		{name: "wide", text: "夜に駆ける 夜", width: 10, want: []string{"夜に駆ける", "夜"}},
		{name: "blank line", text: "one\n\ntwo", width: 10, want: []string{"one", "", "two"}},
		{name: "empty", text: "", width: 10, want: []string{""}},
		{name: "no room", text: "word", width: 0, want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, Wrap(tt.text, tt.width))
		})
	}
}

// TestLoop covers the cells of a text repeated without end:
//   - from its start, from a later cell and around its end.
//   - from a cell counted past its end or before its start.
//   - a wide grapheme cut at the start or the end shows as spaces.
//   - an empty text or no width gives nothing.
func TestLoop(t *testing.T) {
	t.Parallel()

	// tests lists each window with the cells it gives.
	tests := []struct {
		// name names the case.
		name string
		// text is the looping text.
		text string
		// want is the window.
		want string
		// from is the first cell.
		from int
		// width is the window's width.
		width int
	}{
		{name: "start", text: "abc ", from: 0, width: 3, want: "abc"},
		{name: "around the end", text: "abc ", from: 2, width: 5, want: "c abc"},
		{name: "past the end", text: "abc ", from: 9, width: 3, want: "bc "},
		{name: "before the start", text: "abc ", from: -1, width: 3, want: " ab"},
		{name: "wide cut at the start", text: "夜ab", from: 1, width: 3, want: " ab"},
		{name: "wide cut at the end", text: "ab夜", from: 0, width: 3, want: "ab "},
		{name: "empty text", text: "", from: 0, width: 3, want: ""},
		{name: "no width", text: "abc", from: 0, width: 0, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := Loop(tt.text, tt.from, tt.width)

			assert.Equal(t, tt.want, got)
			assert.LessOrEqual(t, Width(got), tt.width)
		})
	}
}
