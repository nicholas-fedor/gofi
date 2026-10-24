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
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// TestDefaultValues covers the view showing every built-in setting at its default until the
// settings are read, with each setting's choices and range.
func TestDefaultValues(t *testing.T) {
	t.Parallel()

	values := defaultValues()

	assert.Len(t, values, len(settings.Builtin().Defs()))
	assert.Equal(t, "auto", values.text(settings.SampleRateKey))
	assert.True(t, values[settings.SampleRateKey].Default)
	assert.Equal(t, []string{"off", "track", "album", "auto"}, values[settings.ReplayGainKey].Def.Choices)
	assert.True(t, values.on(settings.ReplayGainClipKey))
	assert.InDelta(t, 15.0, values.number(settings.LibraryPollKey), 0)
	assert.Empty(t, values.folders())

	lo, hi := values.bounds(settings.ReplayGainPreampKey)
	assert.InDelta(t, -15.0, lo, 0)
	assert.InDelta(t, 15.0, hi, 0)

	lo, hi = values.bounds(settings.ReplayGainKey)
	assert.Zero(t, lo, "a setting with no range")
	assert.Zero(t, hi)
}

// TestSettingValuesOdd covers the values the getters cannot read: a number that is no number,
// a folder list that is no list, and a setting the view does not know.
func TestSettingValuesOdd(t *testing.T) {
	t.Parallel()

	values := defaultValues()
	broken := values[settings.ReplayGainPreampKey]
	broken.Text = "loud"
	values[settings.ReplayGainPreampKey] = broken

	folders := values[settings.LibraryPathsKey]
	folders.Text = "{"
	values[settings.LibraryPathsKey] = folders

	assert.Zero(t, values.number(settings.ReplayGainPreampKey))
	assert.Nil(t, values.folders())
	assert.Empty(t, values.text("no.such"))
	assert.False(t, values.on("no.such"))
}

// TestSettingsLoad covers reading the settings the sections show: nothing to read without a
// lister, the values landing in the view, and a failed read keeping the values shown.
func TestSettingsLoad(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-playback-120x36")
	rig.state.deps.Lister = nil
	assert.Nil(t, rig.state.Load(), "no lister reads nothing")

	def, err := settings.Builtin().Lookup(settings.ReplayGainKey)
	require.NoError(t, err)

	lister := &designtest.SettingsLister{Err: nil, Values: []settings.Value{{Text: "track", Def: def, Default: false}}}
	rig.state.deps.Lister = lister

	msg, ok := rig.state.Load()().(ReadMsg)
	require.True(t, ok)
	require.NoError(t, msg.Err)
	rig.state.landValues(&msg)
	assert.Equal(t, "track", rig.state.values.text(settings.ReplayGainKey))

	lister.Err = errFake
	msg, ok = rig.state.Load()().(ReadMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.Err, errFake)
	assert.Contains(t, msg.Err.Error(), "read settings")

	rig.state.landValues(&msg)
	assert.Equal(t, "track", rig.state.values.text(settings.ReplayGainKey), "a failed read keeps the values shown")
}

// TestSettingsWrite covers a change showing at once and reaching the store, the stored value
// landing in the view, a failed write reading the settings again, and a view without a store
// changing what it shows alone.
func TestSettingsWrite(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-library-120x36")
	music := filepath.Join(xdg.Home, "Music")

	cmd := rig.state.Write(settings.LibraryPathsKey, music)
	assert.Equal(t, []string{music}, rig.state.values.folders(), "the change shows at once")
	require.NotNil(t, cmd)

	msg, ok := cmd().(WrittenMsg)
	require.True(t, ok)
	require.NoError(t, msg.Err)
	assert.Equal(t, []string{settings.LibraryPathsKey + "=" + music}, rig.store.Writes())
	assert.Nil(t, rig.state.landWritten(&msg))
	assert.False(t, rig.state.values[settings.LibraryPathsKey].Default)

	rig.state.landWritten(&WrittenMsg{Err: nil, key: settings.LibraryPathsKey, value: settings.Value{}})
	assert.Equal(t, []string{music}, rig.state.values.folders(), "a store that names no value changes nothing")

	rig.store.Err = errFake
	rig.state.deps.Lister = &designtest.SettingsLister{Err: nil, Values: nil}

	msg, ok = rig.state.Write(settings.ReplayGainKey, "off")().(WrittenMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.Err, errFake)
	assert.Contains(t, msg.Err.Error(), "set "+settings.ReplayGainKey)
	assert.NotNil(t, rig.state.landWritten(&msg), "a failed write reads the settings again")

	rig.state.deps.Store = nil
	assert.Nil(t, rig.state.Write(settings.ReplayGainKey, "track"), "without a store nothing is written")
	assert.Equal(t, "track", rig.state.values.text(settings.ReplayGainKey))

	assert.Nil(t, rig.state.Write(settings.ReplayGainKey, "loud"))
	assert.Equal(t, "track", rig.state.values.text(settings.ReplayGainKey), "a value the setting refuses shows nothing new")
}

// TestSettingsWritesInOrder covers changes of one setting made faster than the store takes them,
// as a held arrow key makes them: the view shows each at once, the first goes to the store, the
// last waits for it in place of the ones between, and a read of the settings in the meantime
// keeps the change shown. Once the last write lands, the view shows what the store holds.
func TestSettingsWritesInOrder(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-playback-120x36")

	first := rig.state.Write(settings.ReplayGainPreampKey, "0.5")
	require.NotNil(t, first)
	assert.Nil(t, rig.state.Write(settings.ReplayGainPreampKey, "1"), "the second change waits")
	assert.Nil(t, rig.state.Write(settings.ReplayGainPreampKey, "1.5"), "and the third takes its place")
	assert.InDelta(t, 1.5, rig.state.values.number(settings.ReplayGainPreampKey), 1e-9, "the view shows the last change")

	def, err := settings.Builtin().Lookup(settings.ReplayGainPreampKey)
	require.NoError(t, err)
	rig.state.landValues(&ReadMsg{Err: nil, values: []settings.Value{{Text: "0", Def: def, Default: true}}})
	assert.InDelta(t, 1.5, rig.state.values.number(settings.ReplayGainPreampKey), 1e-9, "a read keeps the change in flight")

	written, ok := first().(WrittenMsg)
	require.True(t, ok)

	last := rig.state.landWritten(&written)
	require.NotNil(t, last, "the waiting change goes next")
	assert.InDelta(t, 1.5, rig.state.values.number(settings.ReplayGainPreampKey), 1e-9, "the first write lands without going back")

	written, ok = last().(WrittenMsg)
	require.True(t, ok)
	assert.Nil(t, rig.state.landWritten(&written))
	assert.Equal(t, []string{settings.ReplayGainPreampKey + "=0.5", settings.ReplayGainPreampKey + "=1.5"}, rig.store.Writes())
	assert.Equal(t, "1.5", rig.state.values.text(settings.ReplayGainPreampKey))
	assert.Empty(t, rig.state.writes)

	assert.NotNil(t, rig.state.Write(settings.ReplayGainPreampKey, "2"), "with nothing in flight, a change goes at once")
}
