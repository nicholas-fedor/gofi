// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package appearance

import (
	"testing"

	settingstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestExport covers Export… writing the theme under the cursor and naming it and its file. It
// covers a failure coming back in the message. It also covers the exports that write nothing:
// with nothing to write themes with, and with an empty theme list.
func TestExport(t *testing.T) {
	t.Parallel()

	keeper := settingstest.NewThemeFiles(nil)
	keeper.ExportPath = "/themes/exported/catppuccin-mocha.toml"

	rig := boardCursorRig(t)
	rig.state.exporter = keeper

	cmd, ok := rig.state.Click(exportZone{})
	require.True(t, ok)
	require.NotNil(t, cmd)

	mocha := settingstest.Themes(t)[3]
	assert.Equal(t, ask.ThemeExportedMsg{Err: nil, Name: "Catppuccin Mocha", Path: keeper.ExportPath}, cmd())
	assert.Equal(t, []*theme.Theme{mocha}, keeper.Exported, "the theme under the cursor")

	keeper.ExportErr = errFake
	msg, ok := rig.state.export()().(ask.ThemeExportedMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.Err, errFake)

	rig.state.exporter = nil
	assert.Nil(t, rig.state.export(), "nothing writes themes")

	empty := newSettingsRig(t, nil, theme.Pick{Name: "gofi", Mode: theme.ModeAuto})
	empty.state.exporter = keeper
	assert.Nil(t, empty.state.export(), "no theme is under the cursor")
}

// TestUpdate covers the export the context menu's Export… asks for, which exports the theme under
// the cursor as the button does, and a message that is not the section's.
func TestUpdate(t *testing.T) {
	t.Parallel()

	keeper := settingstest.NewThemeFiles(nil)
	keeper.ExportPath = "/themes/exported/catppuccin-mocha.toml"

	rig := boardCursorRig(t)
	rig.state.exporter = keeper

	cmd, ok := rig.state.Update(exportMsg{})
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.Equal(t, ask.ThemeExportedMsg{Err: nil, Name: "Catppuccin Mocha", Path: keeper.ExportPath}, cmd())

	_, ok = rig.state.Update(ask.ImportThemeMsg{})
	assert.False(t, ok)
}
