// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package chrome

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
)

// TestToastTag covers the zone of a toast, by its place in the stack.
func TestToastTag(t *testing.T) {
	t.Parallel()

	assert.Equal(t, ToastZone{Index: 3}, ToastTag(3))
}

// TestDrawTooSmall covers the notice below the minimum window size: gofi's name, then the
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
func trimmed(plain string) []string {
	rows := strings.Split(strings.TrimSuffix(plain, "\n"), "\n")

	for i := range rows {
		rows[i] = strings.TrimRight(rows[i], " ")
	}

	return rows
}
