// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	viewmocks "github.com/nicholas-fedor/gofi/internal/tui/panel/view/mocks"
)

// pingMsg is a message only the test's part takes.
type pingMsg struct{}

// TestParts covers the tabs' registered parts. Registering one makes it its tab's part. A resize
// fits each part to the main panel. A message goes to the parts in turn until one takes it, and
// none takes one that is no part's.
func TestParts(t *testing.T) {
	t.Parallel()

	part := viewmocks.NewMockView(t)
	vw := view{tabs: tabSpecs()}
	area := layout.Rect{Col: 24, Row: 2, Width: 96, Height: 29}

	vw.register(panelview.TabRadio, part)
	assert.Equal(t, part, vw.spec(panelview.TabRadio).part)

	part.EXPECT().Resize(area).Return(nil).Once()
	assert.Nil(t, vw.resizeParts(area))

	part.EXPECT().Update(pingMsg{}).Return(nil, true).Once()
	part.EXPECT().Update(mock.Anything).Return(nil, false).Once()

	_, took := vw.partsMsg(pingMsg{})
	assert.True(t, took)

	_, took = vw.partsMsg(tea.KeyPressMsg{})
	assert.False(t, took)
}
