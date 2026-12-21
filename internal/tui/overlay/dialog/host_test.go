// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dialog

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// TestArea covers where the dialogs show. In the compact layout, they show inside the main panel.
// In the full layout and below it, they show over every row above the player.
func TestArea(t *testing.T) {
	t.Parallel()

	assert.Equal(t, layout.Rect{Col: 1, Row: 3, Width: 78, Height: 15}, Area(80, 24))
	assert.Equal(t, layout.Rect{Col: 0, Row: 0, Width: 120, Height: 30}, Area(120, 36))
	assert.Equal(t, layout.Rect{Col: 0, Row: 0, Width: 37, Height: 7}, Area(37, 12))
}

// TestCloseDialogWithoutDialog covers closing the dialog of a host that shows none, which leaves it
// showing none.
func TestCloseDialogWithoutDialog(t *testing.T) {
	t.Parallel()

	h := emptyHost()

	h.close()
	assert.Nil(t, h.dialog)
}
