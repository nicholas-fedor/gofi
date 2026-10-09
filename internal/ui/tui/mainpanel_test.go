// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestPanelHeight covers the main panel taking the same rows in both layouts that draw it, so
// one count of list rows serves both: 13 rows at 80x24 and 25 at 120x36, as the boards show.
func TestPanelHeight(t *testing.T) {
	t.Parallel()

	assert.Equal(t, compactTop+compactPlayerRows, fullTop+nowPlayingRows,
		"the full layout keeps as many rows above and below the panel as the compact one")
	assert.Equal(t, 13, listRows(24))
	assert.Equal(t, 29, panelHeight(36))
	assert.Equal(t, 25, listRows(36))
	assert.Equal(t, 39, listRows(50))
	assert.Equal(t, 27, searchRows(36))
}
