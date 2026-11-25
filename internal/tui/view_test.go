// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"

	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// TestNewView covers the state a model starts with. It has the Albums tab open with no view in its
// place. The main panel, with every view it holds, is built with the parts. The Up next state is
// left for the model to make.
func TestNewView(t *testing.T) {
	t.Parallel()

	vw := newView(nil)

	assert.Nil(t, vw.panel, "the main panel is built with the parts")
	assert.Nil(t, vw.upNext, "the Up next state is built with the model")

	m, _ := modelOver(t)

	assert.Equal(t, panelview.TabAlbums, m.view.panel.Tabs().Current(), "the model starts on the Albums tab")
	assert.False(t, m.view.panel.Cover().TabHidden(), "no view shows in the Albums tab's place")
}
