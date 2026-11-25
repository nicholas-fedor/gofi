// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"

	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// TestNewView covers the state a model starts with. It has the Albums tab open with no view in its
// place.
func TestNewView(t *testing.T) {
	t.Parallel()

	m, _ := modelOver(t, &modelConfig{})

	assert.Equal(t, panelview.TabAlbums, m.Panel.Tabs().Current(), "the model starts on the Albums tab")
	assert.False(t, m.Panel.Cover().TabHidden(), "no view shows in the Albums tab's place")
}
