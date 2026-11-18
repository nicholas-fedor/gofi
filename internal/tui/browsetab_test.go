// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio/browse"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio/browse/filters"
)

// TestBrowseZonesClosed covers Browse's zones doing nothing once Browse has closed, as a click that
// arrives late does. It also covers a model without a directory leaving them to no one.
func TestBrowseZonesClosed(t *testing.T) {
	t.Parallel()

	r := newRadioRig(t)
	rs := r.m.view.radio

	for _, tag := range []any{browse.FoundZone{Index: 0}, browse.FilterZone{Picker: filters.PickTag}} {
		cmd, ok := rs.Click(tag)
		assert.True(t, ok)
		assert.Nil(t, cmd)
	}

	cmd, _ := rs.DoubleClick(browse.FoundZone{Index: 0})
	assert.Nil(t, cmd)

	cmd, _ = rs.Scroll(browse.FoundZone{Index: 0}, keymap.Down)
	assert.Nil(t, cmd)
	assert.False(t, rs.Browsing())

	m, _, _ := radioRigModel(t, RadioOptions{Stations: nil, Listing: nil, Directory: nil, Picks: nil})

	for _, forward := range []func(tag any) (tea.Cmd, bool){m.view.radio.Click, m.view.radio.DoubleClick} {
		_, ok := forward(browse.FoundZone{Index: 0})
		assert.False(t, ok, "a model without a directory has no Browse")
	}

	_, ok := m.view.radio.Scroll(browse.FoundZone{Index: 0}, keymap.Down)
	assert.False(t, ok)
}
