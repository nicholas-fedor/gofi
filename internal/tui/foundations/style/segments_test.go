// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package style

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
)

// TestDrawRightAligned covers segments ending before the column given, with the gap between
// them. It also covers the first column of each.
func TestDrawRightAligned(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	cv := canvas.New(20, 1, pal.Base)

	cols := DrawRightAligned(cv, 18, 0, PillGap, []Segment{
		{Style: pal.Text, Text: " Auto "}, {Style: pal.Text, Text: " Dark "},
	})

	assert.Equal(t, []int{5, 12}, cols)
	assert.Equal(t, "      Auto   Dark   ", strings.Split(cv.Plain(), "\n")[0])
}
