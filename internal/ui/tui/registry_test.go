// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// titleOf returns a tab's name, as the view's table of tabs holds it.
//
// Parameters:
//   - open: the tab.
//
// Returns:
//   - string: the name.
func titleOf(open tab) string {
	vw := view{tabs: tabSpecs()}

	return vw.spec(open).title
}

// TestTabSpecs covers the table of tabs. It holds one entry for each tab, in the order of their
// numbers, each with a name and, once the model registered its parts, a panel to draw: the part's
// or the tab's own. The zero entry stands for no tab.
func TestTabSpecs(t *testing.T) {
	t.Parallel()

	m, _ := fullTestModel(t)
	specs := m.view.tabs
	require.Len(t, specs, len(tabs()))

	vw := &m.view

	for i, each := range tabs() {
		assert.Equal(t, each, specs[i].kind, "the table follows the tabs' numbers")
		assert.NotEmpty(t, vw.spec(each).title)
		assert.True(t, vw.spec(each).part != nil || vw.spec(each).draw != nil, "tab %d draws", each)
	}

	assert.Equal(t, tab(0), vw.spec(0).kind)
}
