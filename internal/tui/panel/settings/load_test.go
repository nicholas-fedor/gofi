// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/doctor"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/settings"
	settingstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestUpdate covers the outcomes of the view's calls landing: the settings read, a change
// written and the links read. A failed read of the links keeps the links shown. The desktop check
// lands, and a message of something else is left alone.
func TestUpdate(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-playback-120x36")
	state := rig.state

	def, err := settings.Builtin().Lookup(settings.ReplayGainKey)
	require.NoError(t, err)

	cmd, ok := state.Update(ReadMsg{Err: nil, values: []settings.Value{{Text: "track", Def: def, Default: false}}})
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, "track", state.values.Text(settings.ReplayGainKey))

	cmd, ok = state.Update(WrittenMsg{Err: nil, key: settings.ReplayGainKey, value: settings.Value{Text: "off", Def: def, Default: false}})
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, "off", state.values.Text(settings.ReplayGainKey))

	linked := []scrobble.Status{{Service: scrobble.Lastfm, User: "fm", Queued: 0, Linked: true}}

	_, ok = state.Update(LinksMsg{Err: nil, statuses: linked})
	assert.True(t, ok)
	assert.Equal(t, linked, state.links)

	_, ok = state.Update(LinksMsg{Err: errFake, statuses: nil})
	assert.True(t, ok)
	assert.Equal(t, linked, state.links, "a failed read keeps the links shown")

	state.desktop.done = false
	check := doctor.Check{Err: nil, Name: "desktop", Detail: settingstest.BoardDesktop, Warn: ""}

	_, ok = state.Update(DesktopMsg{check: check})
	assert.True(t, ok)
	assert.True(t, state.desktop.done)
	assert.Equal(t, check, state.desktop.check)

	_, ok = state.Update(keptMsg{pick: state.kept})
	assert.False(t, ok, "a message the view did not ask for")
}

// TestExport covers Export… writing the theme under the cursor and naming it and its file. It
// covers a failure coming back in the message. It also covers the exports that write nothing:
// with nothing to write themes with, and with an empty theme list.
func TestExport(t *testing.T) {
	t.Parallel()

	keeper := settingstest.NewThemeKeeper(nil)
	keeper.ExportPath = "/themes/exported/catppuccin-mocha.toml"

	rig := boardCursorRig(t)
	rig.state.deps.Exporter = keeper

	cmd, ok := rig.state.Click(ExportZone{})
	require.True(t, ok)
	require.NotNil(t, cmd)

	mocha := settingstest.Themes(t)[3]
	assert.Equal(t, ask.ThemeExportedMsg{Err: nil, Name: "Catppuccin Mocha", Path: keeper.ExportPath}, cmd())
	assert.Equal(t, []*theme.Theme{mocha}, keeper.Exported, "the theme under the cursor")

	keeper.ExportErr = errFake
	msg, ok := rig.state.Export()().(ask.ThemeExportedMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.Err, errFake)

	rig.state.deps.Exporter = nil
	assert.Nil(t, rig.state.Export(), "nothing writes themes")

	empty := newSettingsRig(t, nil, theme.Pick{Name: "gofi", Mode: theme.ModeAuto})
	empty.state.deps.Exporter = keeper
	assert.Nil(t, empty.state.Export(), "no theme is under the cursor")
}
