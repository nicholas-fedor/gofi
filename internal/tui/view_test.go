// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"

	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// TestNewView covers the state a model starts with. It has the Albums tab open with no view in its
// place. The tabs and the cover, with the Now playing and Search views they hold, are built with
// the parts. The views that drive the model and the Up next state are left for the model to make.
func TestNewView(t *testing.T) {
	t.Parallel()

	vw := newView(nil)

	assert.Nil(t, vw.tabs, "the tabs are built with the parts")
	assert.Nil(t, vw.cover, "the cover is built with the parts")
	assert.Nil(t, vw.upNext, "the Up next state is built with the model")
	assert.Nil(t, vw.queue)
	assert.Nil(t, vw.artists)
	assert.Nil(t, vw.tracks)
	assert.Nil(t, vw.albums)

	m, _ := modelOver(t)

	assert.Equal(t, panelview.TabAlbums, m.view.tabs.Current(), "the model starts on the Albums tab")
	assert.False(t, m.view.cover.TabHidden(), "no view shows in the Albums tab's place")
}
