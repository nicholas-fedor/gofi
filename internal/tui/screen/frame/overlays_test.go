// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package frame

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
)

// TestDrawTooSmall covers the notice below the minimum window size, with gofi's name and then the
// message and the size the window needs.
func TestDrawTooSmall(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	cv := canvas.New(29, 3, pal.Base)

	drawTooSmall(cv, pal)

	assert.Equal(t, []string{" gofi", " Window too small", " needs at least 30×5"},
		trimmed(cv.Plain()))
}

// trimmed returns the rows of a plain frame without their trailing spaces.
//
// Parameters:
//   - plain: the frame's plain text.
//
// Returns:
//   - []string: the rows.
func trimmed(plain string) []string {
	rows := strings.Split(strings.TrimSuffix(plain, "\n"), "\n")

	for i := range rows {
		rows[i] = strings.TrimRight(rows[i], " ")
	}

	return rows
}
