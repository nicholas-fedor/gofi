// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"path/filepath"
	"testing"

	"github.com/adrg/xdg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
	settingstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
)

// TestSettingsLoad covers reading the settings the sections show. Without a lister there is
// nothing to read. The values land in the view, and a failed read keeps the values shown.
func TestSettingsLoad(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-playback-120x36")
	rig.state.deps.Lister = nil
	assert.Nil(t, rig.state.Open(), "no lister reads nothing")

	def, err := settings.Builtin().Lookup(settings.ReplayGainKey)
	require.NoError(t, err)

	lister := &settingstest.Lister{Err: nil, Values: []settings.Value{{Text: "track", Def: def, Default: false}}}
	rig.state.deps.Lister = lister

	msg, ok := rig.state.Open()().(ReadMsg)
	require.True(t, ok)
	require.NoError(t, msg.Err)
	rig.state.landValues(&msg)
	assert.Equal(t, "track", rig.state.values.Text(settings.ReplayGainKey))

	lister.Err = errFake
	msg, ok = rig.state.Open()().(ReadMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.Err, errFake)
	assert.Contains(t, msg.Err.Error(), "read settings")

	rig.state.landValues(&msg)
	assert.Equal(t, "track", rig.state.values.Text(settings.ReplayGainKey), "a failed read keeps the values shown")
}

// TestSettingsWrite covers a change showing at once and reaching the store. The stored value
// lands in the view, and a failed write reads the settings again. A view without a store changes
// what it shows alone.
func TestSettingsWrite(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-library-120x36")
	music := filepath.Join(xdg.Home, "Music")

	cmd := rig.state.write(settings.LocalPathsKey, music)
	assert.Equal(t, []string{music}, rig.state.values.Folders(), "the change shows at once")
	require.NotNil(t, cmd)

	msg, ok := cmd().(WrittenMsg)
	require.True(t, ok)
	require.NoError(t, msg.Err)
	assert.Equal(t, []string{settings.LocalPathsKey + "=" + music}, rig.store.Writes())
	assert.Nil(t, rig.state.landWritten(&msg))
	assert.False(t, rig.state.values[settings.LocalPathsKey].Default)

	rig.state.landWritten(&WrittenMsg{Err: nil, key: settings.LocalPathsKey, value: settings.Value{}})
	assert.Equal(t, []string{music}, rig.state.values.Folders(), "a store that names no value changes nothing")

	rig.store.Err = errFake
	rig.state.deps.Lister = &settingstest.Lister{Err: nil, Values: nil}

	msg, ok = rig.state.write(settings.ReplayGainKey, "off")().(WrittenMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.Err, errFake)
	assert.Contains(t, msg.Err.Error(), "set "+settings.ReplayGainKey)
	assert.NotNil(t, rig.state.landWritten(&msg), "a failed write reads the settings again")

	rig.state.deps.Store = nil
	assert.Nil(t, rig.state.write(settings.ReplayGainKey, "track"), "without a store nothing is written")
	assert.Equal(t, "track", rig.state.values.Text(settings.ReplayGainKey))

	assert.Nil(t, rig.state.write(settings.ReplayGainKey, "loud"))
	assert.Equal(t, "track", rig.state.values.Text(settings.ReplayGainKey), "a value the setting refuses shows nothing new")
}

// TestSettingsWritesInOrder covers changes of one setting made faster than the store takes them,
// as a held arrow key makes them. The view shows each at once, and the first goes to the store.
// The last waits for it in place of the ones between. A read of the settings in the meantime
// keeps the change shown. Once the last write lands, the view shows what the store holds.
func TestSettingsWritesInOrder(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-playback-120x36")

	first := rig.state.write(settings.ReplayGainPreampKey, "0.5")
	require.NotNil(t, first)
	assert.Nil(t, rig.state.write(settings.ReplayGainPreampKey, "1"), "the second change waits")
	assert.Nil(t, rig.state.write(settings.ReplayGainPreampKey, "1.5"), "and the third takes its place")
	assert.InDelta(t, 1.5, rig.state.values.Number(settings.ReplayGainPreampKey), 1e-9, "the view shows the last change")

	def, err := settings.Builtin().Lookup(settings.ReplayGainPreampKey)
	require.NoError(t, err)
	rig.state.landValues(&ReadMsg{Err: nil, values: []settings.Value{{Text: "0", Def: def, Default: true}}})
	assert.InDelta(t, 1.5, rig.state.values.Number(settings.ReplayGainPreampKey), 1e-9, "a read keeps the change in flight")

	written, ok := first().(WrittenMsg)
	require.True(t, ok)

	last := rig.state.landWritten(&written)
	require.NotNil(t, last, "the waiting change goes next")
	assert.InDelta(t, 1.5, rig.state.values.Number(settings.ReplayGainPreampKey), 1e-9, "the first write lands without going back")

	written, ok = last().(WrittenMsg)
	require.True(t, ok)
	assert.Nil(t, rig.state.landWritten(&written))
	assert.Equal(t, []string{settings.ReplayGainPreampKey + "=0.5", settings.ReplayGainPreampKey + "=1.5"}, rig.store.Writes())
	assert.Equal(t, "1.5", rig.state.values.Text(settings.ReplayGainPreampKey))
	assert.False(t, rig.state.writes.Busy(settings.ReplayGainPreampKey), "no write is in flight")

	assert.NotNil(t, rig.state.write(settings.ReplayGainPreampKey, "2"), "with nothing in flight, a change goes at once")
}
