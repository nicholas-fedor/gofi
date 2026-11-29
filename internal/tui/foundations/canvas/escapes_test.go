// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package canvas

import (
	"image/color"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestRenderCachesStyles covers the escape sequences a canvas renders being kept by style.
func TestRenderCachesStyles(t *testing.T) {
	t.Parallel()

	red := color.RGBA{R: 0xFF, A: 0xFF}

	c := New(2, 1, Style{FG: red})
	first := c.Render()
	assert.Equal(t, first, c.Render())
	assert.Len(t, c.escapes.byStyle, 1)
}
