// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"path/filepath"
	"sync"
	"testing"

	"github.com/adrg/xdg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
)

// TestDefaultValues covers the view showing every built-in setting at its default until the
// settings are read, with each setting's choices and range.
func TestDefaultValues(t *testing.T) {
	t.Parallel()

	values := defaultValues()

	assert.Len(t, values, len(settings.Builtin().Defs()))
	assert.Equal(t, "44100", values.text(sampleRateKey))
	assert.True(t, values[sampleRateKey].Default)
	assert.Equal(t, []string{"off", "track", "album", "auto"}, values[replayGainKey].Def.Choices)
	assert.True(t, values.on(clipKey))
	assert.InDelta(t, 15.0, values.number(pollMinutesKey), 0)
	assert.Empty(t, values.folders())

	lo, hi := values.bounds(preampKey)
	assert.InDelta(t, -15.0, lo, 0)
	assert.InDelta(t, 15.0, hi, 0)

	lo, hi = values.bounds(replayGainKey)
	assert.Zero(t, lo, "a setting with no range")
	assert.Zero(t, hi)
}

// TestSettingValuesOdd covers the values the getters cannot read: a number that is no number,
// a folder list that is no list, and a setting the view does not know.
func TestSettingValuesOdd(t *testing.T) {
	t.Parallel()

	values := defaultValues()
	broken := values[preampKey]
	broken.Text = "loud"
	values[preampKey] = broken

	folders := values[libraryPathsKey]
	folders.Text = "{"
	values[libraryPathsKey] = folders

	assert.Zero(t, values.number(preampKey))
	assert.Nil(t, values.folders())
	assert.Empty(t, values.text("no.such"))
	assert.False(t, values.on("no.such"))
}

// TestSettingsLoad covers reading the settings the sections show: nothing to read without a
// lister, the values landing in the view, and a failed read keeping the values shown.
func TestSettingsLoad(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-playback-120x36")
	rig.state.lister = nil
	assert.Nil(t, rig.state.load(), "no lister reads nothing")

	def, err := settings.Builtin().Lookup(replayGainKey)
	require.NoError(t, err)

	lister := &fakeLister{err: nil, values: []settings.Value{{Text: "track", Def: def, Default: false}}}
	rig.state.lister = lister

	msg, ok := rig.state.load()().(settingsReadMsg)
	require.True(t, ok)
	require.NoError(t, msg.err)
	rig.state.landValues(&msg)
	assert.Equal(t, "track", rig.state.values.text(replayGainKey))

	lister.err = errFake
	msg, ok = rig.state.load()().(settingsReadMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.err, errFake)
	assert.Contains(t, msg.err.Error(), "read settings")

	rig.state.landValues(&msg)
	assert.Equal(t, "track", rig.state.values.text(replayGainKey), "a failed read keeps the values shown")
}

// TestSettingsWrite covers a change showing at once and reaching the store, the stored value
// landing in the view, a failed write reading the settings again, and a view without a store
// changing what it shows alone.
func TestSettingsWrite(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-library-120x36")
	music := filepath.Join(xdg.Home, "Music")

	cmd := rig.state.write(libraryPathsKey, music)
	assert.Equal(t, []string{music}, rig.state.values.folders(), "the change shows at once")
	require.NotNil(t, cmd)

	msg, ok := cmd().(settingWrittenMsg)
	require.True(t, ok)
	require.NoError(t, msg.err)
	assert.Equal(t, []string{libraryPathsKey + "=" + music}, rig.store.taken())
	assert.Nil(t, rig.state.landWritten(&msg))
	assert.False(t, rig.state.values[libraryPathsKey].Default)

	rig.state.landWritten(&settingWrittenMsg{err: nil, key: libraryPathsKey, value: settings.Value{}})
	assert.Equal(t, []string{music}, rig.state.values.folders(), "a store that names no value changes nothing")

	rig.store.err = errFake
	rig.state.lister = &fakeLister{err: nil, values: nil}

	msg, ok = rig.state.write(replayGainKey, "off")().(settingWrittenMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.err, errFake)
	assert.Contains(t, msg.err.Error(), "set "+replayGainKey)
	assert.NotNil(t, rig.state.landWritten(&msg), "a failed write reads the settings again")

	rig.state.store = nil
	assert.Nil(t, rig.state.write(replayGainKey, "track"), "without a store nothing is written")
	assert.Equal(t, "track", rig.state.values.text(replayGainKey))

	assert.Nil(t, rig.state.write(replayGainKey, "loud"))
	assert.Equal(t, "track", rig.state.values.text(replayGainKey), "a value the setting refuses shows nothing new")
}

// TestParsingStore covers the test store answering as the settings would, and refusing a key
// no setting has.
func TestParsingStore(t *testing.T) {
	t.Parallel()

	store := &parsingStore{err: nil, writes: nil, mu: sync.Mutex{}}

	value, err := store.Set(t.Context(), clipKey, []string{"false"})
	require.NoError(t, err)
	assert.Equal(t, textFalse, value.Text)

	_, err = store.Set(t.Context(), "no.such", []string{"x"})
	require.ErrorIs(t, err, settings.ErrUnknownKey)

	_, err = store.Set(t.Context(), clipKey, []string{"maybe"})
	require.Error(t, err)
	assert.NotErrorIs(t, err, settings.ErrUnknownKey)
}

// TestSettingsWritesInOrder covers changes of one setting made faster than the store takes them,
// as a held arrow key makes them: the view shows each at once, the first goes to the store, the
// last waits for it in place of the ones between, and a read of the settings in the meantime
// keeps the change shown. Once the last write lands, the view shows what the store holds.
func TestSettingsWritesInOrder(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-playback-120x36")

	first := rig.state.write(preampKey, "0.5")
	require.NotNil(t, first)
	assert.Nil(t, rig.state.write(preampKey, "1"), "the second change waits")
	assert.Nil(t, rig.state.write(preampKey, "1.5"), "and the third takes its place")
	assert.InDelta(t, 1.5, rig.state.values.number(preampKey), 1e-9, "the view shows the last change")

	def, err := settings.Builtin().Lookup(preampKey)
	require.NoError(t, err)
	rig.state.landValues(&settingsReadMsg{err: nil, values: []settings.Value{{Text: "0", Def: def, Default: true}}})
	assert.InDelta(t, 1.5, rig.state.values.number(preampKey), 1e-9, "a read keeps the change in flight")

	written, ok := first().(settingWrittenMsg)
	require.True(t, ok)

	last := rig.state.landWritten(&written)
	require.NotNil(t, last, "the waiting change goes next")
	assert.InDelta(t, 1.5, rig.state.values.number(preampKey), 1e-9, "the first write lands without going back")

	written, ok = last().(settingWrittenMsg)
	require.True(t, ok)
	assert.Nil(t, rig.state.landWritten(&written))
	assert.Equal(t, []string{preampKey + "=0.5", preampKey + "=1.5"}, rig.store.taken())
	assert.Equal(t, "1.5", rig.state.values.text(preampKey))
	assert.Empty(t, rig.state.writes)

	assert.NotNil(t, rig.state.write(preampKey, "2"), "with nothing in flight, a change goes at once")
}
