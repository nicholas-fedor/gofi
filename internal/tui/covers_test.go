// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
	coverstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/covers"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// TestGraphicsMsgWithoutArtwork covers a model drawing no covers leaving the messages alone.
func TestGraphicsMsgWithoutArtwork(t *testing.T) {
	t.Parallel()

	m := &Model{}

	_, ok := m.graphicsMsg(tea.EnvMsg{})
	assert.False(t, ok)

	_, ok = m.graphicsMsg(tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
	assert.False(t, ok)
}

// landing hands a message to the model and runs every command it starts, so the covers it asks
// for land.
//
// Parameters:
//   - t: the test.
//   - m: the model.
//   - msg: the message.
func landing(t *testing.T, m *Model, msg tea.Msg) {
	t.Helper()

	_, cmd := m.Update(msg)
	drain(t, m, cmd)
}

// sixelModel returns a model that draws covers as sixel in truecolor, its terminal having
// answered the probe with a 10 by 20 pixel cell.
//
// Parameters:
//   - t: the test.
//   - mouse: whether the model takes the mouse.
//
// Returns:
//   - *Model: the model, 120 by 36 cells.
func sixelModel(t *testing.T, mouse bool) *Model {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	m := newModel(t.Context(), mocks.NewMockControls(t), &modelOptions{
		Listed: []source.Connection{coverstest.Source(t, coverstest.Albums(0))}, Themes: themes, Theme: "gofi",
		Appearance: "dark", Log: zerolog.Nop(), Covers: coverstest.Known(), CoverArt: "sixel", Mouse: mouse,
	})

	m.Update(tea.EnvMsg{})
	m.Update(uv.CellSizeEvent{Width: 10, Height: 20})
	m.Update(uv.PrimaryDeviceAttributesEvent{62, 4})
	landing(t, m, tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
	landing(t, m, tea.WindowSizeMsg{Width: 120, Height: 36})

	return m
}

// TestSixelStalePaint covers a paint that a later one replaced drawing nothing, and the paint of
// a frame that places no image being dropped.
func TestSixelStalePaint(t *testing.T) {
	t.Parallel()

	m := sixelModel(t, false)

	landing(t, m, live.StateMsg(coverstest.Playing(source.LocalKey, coverstest.CoverRef)))
	require.NotEmpty(t, m.sixel.Shown())

	stale := m.sixel.Due()

	m.sixel.Show(nil)
	assert.Nil(t, m.planSixels(nil), "a frame without images plans no paint")
	assert.Nil(t, m.sixel.Paint(stale), "a stale paint")
	assert.Nil(t, m.sixel.Paint(m.sixel.Due()), "nothing to draw")
}
