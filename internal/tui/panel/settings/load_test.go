// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/adrg/xdg"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	settingstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/settings/scrobbling"
)

// TestUpdate covers the outcomes of the view's calls landing: the settings read, a change
// written and the links read. A failed read of the links keeps the links shown. The view takes in
// the desktop check, and a message of something else is left alone.
func TestUpdate(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-playback-120x36")
	state := rig.state

	def, err := settings.Builtin().Lookup(settings.ReplayGainKey)
	require.NoError(t, err)

	cmd, ok := state.Update(readMsg{Err: nil, values: []settings.Value{{Text: "track", Def: def, Default: false}}})
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, "track", state.values.Text(settings.ReplayGainKey))

	cmd, ok = state.Update(writtenMsg{Err: nil, key: settings.ReplayGainKey, value: settings.Value{Text: "off", Def: def, Default: false}})
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, "off", state.values.Text(settings.ReplayGainKey))

	links := &settingstest.ScrobbleLinks{Statuses: nil, Err: nil}
	state = settingsBoardState(t, "settings-playback-120x36", func(deps *Deps) { deps.Links = links })

	links.Statuses = []scrobble.Status{{Service: scrobble.Lastfm, User: "fm", Queued: 0, Linked: true}}

	_, ok = state.Update(state.scrobbling.LoadLinks()())
	assert.True(t, ok)
	assert.Equal(t, "linked as fm · 0 queued", labelOf(state.scrobbling.Lines(""), "Last.fm").Value.Text)

	links.Err = errFake

	_, ok = state.Update(state.scrobbling.LoadLinks()())
	assert.True(t, ok)
	assert.Equal(t, "linked as fm · 0 queued", labelOf(state.scrobbling.Lines(""), "Last.fm").Value.Text,
		"a failed read keeps the links shown")

	checks := newBoardRig(t, func(deps *Deps) {
		deps.Probe, deps.Terminals = settingstest.BoardProbe, settingstest.BoardTerminals{}
	}).state

	for _, msg := range designtest.RunCmds(checks.showSection(sectionDesktop)) {
		_, ok = checks.Update(msg)
		assert.True(t, ok, "%T", msg)
	}

	assert.Contains(t, labelOf(checks.lines(), statusLabel).Value.Text, settingstest.BoardDesktop, "the check lands")

	_, ok = state.Update(keptMsg{pick: theme.Pick{}})
	assert.False(t, ok, "a message the view did not ask for")
}

// TestNoted covers the view's own messages.
//
// Each failure in them is logged once, and a message of something else is left to the caller.
func TestNoted(t *testing.T) {
	t.Parallel()

	var logs strings.Builder

	log := zerolog.New(&logs)

	for _, msg := range []any{
		readMsg{Err: errFake, values: nil},
		writtenMsg{Err: errFake, key: "", value: settings.Value{}},
		scrobbling.LinksMsg{Err: errFake},
		readMsg{Err: nil, values: nil},
	} {
		assert.True(t, Noted(msg, &log), "%T", msg)
	}

	checks := newBoardRig(t, func(deps *Deps) {
		deps.Probe, deps.Terminals = settingstest.BoardProbe, settingstest.BoardTerminals{}
	}).state

	for _, msg := range designtest.RunCmds(checks.showSection(sectionDesktop)) {
		assert.True(t, Noted(msg, &log), "%T", msg)
	}

	assert.False(t, Noted(keptMsg{pick: theme.Pick{}}, &log), "a message the view did not send")
	assert.Equal(t, 3, strings.Count(logs.String(), errFake.Error()))

	for _, what := range []string{
		"could not read the settings", "could not change the setting", "could not read the scrobble links",
	} {
		assert.Contains(t, logs.String(), what)
	}
}

// TestSettingsLoad covers reading the settings the sections show. Without a lister there is
// nothing to read. The view shows the values read, and a failed read keeps the values shown.
func TestSettingsLoad(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-playback-120x36")
	rig.state.lister = nil
	assert.Nil(t, rig.state.Open(), "no lister reads nothing")

	def, err := settings.Builtin().Lookup(settings.ReplayGainKey)
	require.NoError(t, err)

	lister := &settingstest.Lister{Err: nil, Values: []settings.Value{{Text: "track", Def: def, Default: false}}}
	rig.state.lister = lister

	msg, ok := rig.state.Open()().(readMsg)
	require.True(t, ok)
	require.NoError(t, msg.Err)
	rig.state.landValues(&msg)
	assert.Equal(t, "track", rig.state.values.Text(settings.ReplayGainKey))

	lister.Err = errFake
	msg, ok = rig.state.Open()().(readMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.Err, errFake)
	assert.Contains(t, msg.Err.Error(), "read settings")

	rig.state.landValues(&msg)
	assert.Equal(t, "track", rig.state.values.Text(settings.ReplayGainKey), "a failed read keeps the values shown")
}

// TestSettingsWrite covers a change showing at once and reaching the store. The view then shows
// the stored value, and a failed write reads the settings again. A view without a store changes
// what it shows alone.
func TestSettingsWrite(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-library-120x36")
	music := filepath.Join(xdg.Home, "Music")

	cmd := rig.state.Write(settings.LocalPathsKey, music)
	assert.Equal(t, []string{music}, rig.state.values.Folders(), "the change shows at once")
	require.NotNil(t, cmd)

	msg, ok := cmd().(writtenMsg)
	require.True(t, ok)
	require.NoError(t, msg.Err)
	assert.Equal(t, []string{settings.LocalPathsKey + "=" + music}, rig.store.Writes())
	assert.Nil(t, rig.state.landWritten(&msg))
	assert.False(t, rig.state.values[settings.LocalPathsKey].Default)

	rig.state.landWritten(&writtenMsg{Err: nil, key: settings.LocalPathsKey, value: settings.Value{}})
	assert.Equal(t, []string{music}, rig.state.values.Folders(), "a store that names no value changes nothing")

	rig.store.Err = errFake
	rig.state.lister = &settingstest.Lister{Err: nil, Values: nil}

	msg, ok = rig.state.Write(settings.ReplayGainKey, "off")().(writtenMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.Err, errFake)
	assert.Contains(t, msg.Err.Error(), "set "+settings.ReplayGainKey)
	assert.NotNil(t, rig.state.landWritten(&msg), "a failed write reads the settings again")

	rig.state.store = nil
	assert.Nil(t, rig.state.Write(settings.ReplayGainKey, "track"), "without a store nothing is written")
	assert.Equal(t, "track", rig.state.values.Text(settings.ReplayGainKey))

	assert.Nil(t, rig.state.Write(settings.ReplayGainKey, "loud"))
	assert.Equal(t, "track", rig.state.values.Text(settings.ReplayGainKey), "a value the setting refuses shows nothing new")
}

// TestSettingsWritesInOrder covers changes of one setting made faster than the store takes them,
// as a held arrow key makes them. The view shows each at once, and the first goes to the store.
// The last waits for it in place of the ones between. A read of the settings in the meantime
// keeps the change shown. Once the last write is done, the view shows the stored value.
func TestSettingsWritesInOrder(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-playback-120x36")

	first := rig.state.Write(settings.ReplayGainPreampKey, "0.5")
	require.NotNil(t, first)
	assert.Nil(t, rig.state.Write(settings.ReplayGainPreampKey, "1"), "the second change waits")
	assert.Nil(t, rig.state.Write(settings.ReplayGainPreampKey, "1.5"), "and the third takes its place")
	assert.InDelta(t, 1.5, rig.state.values.Number(settings.ReplayGainPreampKey), 1e-9, "the view shows the last change")

	def, err := settings.Builtin().Lookup(settings.ReplayGainPreampKey)
	require.NoError(t, err)
	rig.state.landValues(&readMsg{Err: nil, values: []settings.Value{{Text: "0", Def: def, Default: true}}})
	assert.InDelta(t, 1.5, rig.state.values.Number(settings.ReplayGainPreampKey), 1e-9, "a read keeps the change in flight")

	written, ok := first().(writtenMsg)
	require.True(t, ok)

	last := rig.state.landWritten(&written)
	require.NotNil(t, last, "the waiting change goes next")
	assert.InDelta(t, 1.5, rig.state.values.Number(settings.ReplayGainPreampKey), 1e-9, "the first write lands without going back")

	written, ok = last().(writtenMsg)
	require.True(t, ok)
	assert.Nil(t, rig.state.landWritten(&written))
	assert.Equal(t, []string{settings.ReplayGainPreampKey + "=0.5", settings.ReplayGainPreampKey + "=1.5"}, rig.store.Writes())
	assert.Equal(t, "1.5", rig.state.values.Text(settings.ReplayGainPreampKey))
	assert.False(t, rig.state.writes.Busy(settings.ReplayGainPreampKey), "no write is in flight")

	assert.NotNil(t, rig.state.Write(settings.ReplayGainPreampKey, "2"), "with nothing in flight, a change goes at once")
}
