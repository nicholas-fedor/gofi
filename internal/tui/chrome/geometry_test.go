// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package chrome

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// TestUpNextRows covers the Up next panel showing the main panel's rows inside its border.
func TestUpNextRows(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 27, UpNextRows(36))
}

// TestDialogArea covers where the dialogs show: inside the main panel in the compact layout, and
// over every row above the player in the full layout and below it.
func TestDialogArea(t *testing.T) {
	t.Parallel()

	assert.Equal(t, layout.Rect{Col: 1, Row: 3, Width: 78, Height: 15}, DialogArea(80, 24))
	assert.Equal(t, layout.Rect{Col: 0, Row: 0, Width: 120, Height: 30}, DialogArea(120, 36))
	assert.Equal(t, layout.Rect{Col: 0, Row: 0, Width: 37, Height: 7}, DialogArea(37, 12))
}
