// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package graphics

import (
	"image"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestEncodePainted covers the size each protocol draws a picture at, over 4 by 2 cells of 10 by 19
// pixels. iTerm2 fills the cells, and sixel draws a whole number of sixel bands.
func TestEncodePainted(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		prefix   string
		protocol Protocol
		want     image.Point
	}{
		{protocol: ITerm2, want: image.Pt(40, 38), prefix: "\x1b]1337;File="},
		{protocol: Sixel, want: image.Pt(40, 36), prefix: "\x1bP0;1q"},
	} {
		t.Run(tt.protocol.String(), func(t *testing.T) {
			t.Parallel()

			var drawn image.Point

			seq, err := EncodePainted(tt.protocol, 4, 2, Size{Width: 10, Height: 19}, func(width, height int) image.Image {
				drawn = image.Pt(width, height)

				return picture(width, height)
			})
			require.NoError(t, err)
			assert.Equal(t, tt.want, drawn)
			assert.True(t, strings.HasPrefix(seq, tt.prefix), "%.20q", seq)
		})
	}
}

// TestPaint covers drawing painted images at their cells:
//   - the cursor is saved first and put back last.
//   - each image follows a move to its top left cell, counted from 1.
//   - no image draws nothing.
func TestPaint(t *testing.T) {
	t.Parallel()

	places := []Place{{Image: "<a>", Col: 0, Row: 2}, {Image: "<b>", Col: 26, Row: 3}}

	assert.Equal(t, "\x1b7\x1b[3;1H<a>\x1b[4;27H<b>\x1b8", Paint(places))
	assert.Empty(t, Paint(nil))
}
