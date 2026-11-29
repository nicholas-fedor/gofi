// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package canvas

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestFitAndWidth covers Fit truncating with an ellipsis and Width counting display columns.
// It also covers the canvas dimensions, with negative sizes clamped to zero.
func TestFitAndWidth(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "Massi…", Fit("Massive Attack", 6))
	assert.Equal(t, "Air", Fit("Air", 6))
	assert.Empty(t, Fit("Air", 0))
	assert.Equal(t, 4, Width("夜に"))
	assert.Equal(t, 8, New(8, 3, Style{}).Width())
	assert.Equal(t, 3, New(8, 3, Style{}).Height())
	assert.Equal(t, 0, New(-1, -1, Style{}).Width())
}

// TestFitTail covers FitTail keeping the end of text that is too wide behind an ellipsis. Text
// that fits is kept whole.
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
