// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
	settingstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	settingsview "github.com/nicholas-fedor/gofi/internal/tui/panel/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/settings/appearance"
)

// TestSavePick covers both settings being written, and a failed write wrapped with its cause.
func TestSavePick(t *testing.T) {
	t.Parallel()

	store := settingstest.NewSettingsStore()

	require.NoError(t, savePick(t.Context(), store, theme.Pick{Name: "nord", Mode: theme.ModeDark}))
	assert.Equal(t, []string{"ui.theme=nord", "ui.appearance=dark"}, store.Writes())

	failed := errors.New("database is locked")
	store = settingstest.NewSettingsStore()
	store.Err = failed

	err := savePick(t.Context(), store, theme.Pick{Name: "nord", Mode: theme.ModeDark})
	require.ErrorIs(t, err, failed)
	assert.Contains(t, err.Error(), "keep theme")
	assert.Len(t, store.Writes(), 2, "a failed theme write still writes the appearance")
}

// TestSettingsKeepsPicksWithoutStore covers enter in the Settings view of a model without settings
// keeping the pick for the session only.
func TestSettingsKeepsPicksWithoutStore(t *testing.T) {
	t.Parallel()

	none, _ := fullTestModel(t)
	press(t, none, keyRune(','))
	press(t, none, keyCode(tea.KeyDown))
	assert.Nil(t, press(t, none, keyCode(tea.KeyEnter)), "without a store the keep writes nothing")
}

// TestSettingsZonesWithoutTheView covers clicks, double-clicks and the wheel on the Settings
// view's zones once it closed: no view takes them.
func TestSettingsZonesWithoutTheView(t *testing.T) {
	t.Parallel()

	m, _ := settingsModel(t, nil)
	m.view.panel.Cover().CloseSettings()

	for _, zone := range []any{
		settingsview.SectionZone{Section: settingsview.SectionPlayback},
		pane.LineZone{Stop: 0},
		pane.PillZone{Stop: 0, Pill: 0},
		pane.StepZone{Stop: 0, By: 1},
		pane.ButtonZone{Stop: 0, Button: 0},
		appearance.ThemeRowZone{Index: 0},
	} {
		cmd, ok := pointClick(m, zone)
		assert.False(t, ok, "%T", zone)
		assert.Nil(t, cmd, "%T", zone)
	}

	_, ok := pointDoubleClick(m, appearance.ThemeRowZone{Index: 0})
	assert.False(t, ok)

	_, ok = pointScroll(m, pane.LineZone{Stop: 0}, keymap.Up)
	assert.False(t, ok)
}

// pointClick offers a click of a zone to the views the pointer acts on, in their order.
//
// Parameters:
//   - m: the model.
//   - tag: the zone's tag.
//
// Returns:
//   - tea.Cmd: the command the view that took it starts, or nil.
//   - bool: whether a view took it.
func pointClick(m *Model, tag any) (tea.Cmd, bool) {
	for _, each := range m.view.panel.Pointers() {
		if cmd, ok := each.Click(tag); ok {
			return cmd, true
		}
	}

	return nil, false
}

// pointDoubleClick offers a double-click of a zone to the views the pointer acts on, in their
// order.
//
// Parameters:
//   - m: the model.
//   - tag: the zone's tag.
//
// Returns:
//   - tea.Cmd: the command the view that took it starts, or nil.
//   - bool: whether a view took it.
func pointDoubleClick(m *Model, tag any) (tea.Cmd, bool) {
	for _, each := range m.view.panel.Pointers() {
		if cmd, ok := each.DoubleClick(tag); ok {
			return cmd, true
		}
	}

	return nil, false
}

// pointScroll offers a step of the wheel over a zone to the views the pointer acts on, in their
// order.
//
// Parameters:
//   - m: the model.
//   - tag: the zone's tag.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: the command the view that took it starts, or nil.
//   - bool: whether a view took it.
func pointScroll(m *Model, tag any, key string) (tea.Cmd, bool) {
	for _, each := range m.view.panel.Pointers() {
		if cmd, ok := each.Scroll(tag, key); ok {
			return cmd, true
		}
	}

	return nil, false
}
