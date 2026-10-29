// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// TestExport covers Export… writing the theme under the cursor and naming it and its file. It
// covers a failure coming back in the message. It also covers the exports that write nothing:
// with nothing to write themes with, and with an empty theme list.
func TestExport(t *testing.T) {
	t.Parallel()

	keeper := designtest.NewThemeKeeper(nil)
	keeper.ExportPath = "/themes/exported/catppuccin-mocha.toml"

	rig := boardCursorRig(t)
	rig.state.deps.Exporter = keeper

	cmd, ok := rig.state.Click(ExportZone{})
	require.True(t, ok)
	require.NotNil(t, cmd)

	mocha := designtest.SettingsThemes(t)[3]
	assert.Equal(t, ExportedMsg{Err: nil, Name: "Catppuccin Mocha", Path: keeper.ExportPath}, cmd())
	assert.Equal(t, []*theme.Theme{mocha}, keeper.Exported, "the theme under the cursor")

	keeper.ExportErr = errFake
	msg, ok := rig.state.Export()().(ExportedMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.Err, errFake)

	rig.state.deps.Exporter = nil
	assert.Nil(t, rig.state.Export(), "nothing writes themes")

	empty := newSettingsRig(t, nil, theme.Pick{Name: "gofi", Mode: theme.ModeAuto})
	empty.state.deps.Exporter = keeper
	assert.Nil(t, empty.state.Export(), "no theme is under the cursor")
}
