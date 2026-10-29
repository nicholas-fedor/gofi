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
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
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
	assert.Equal(t, "track", state.values.text(settings.ReplayGainKey))

	cmd, ok = state.Update(WrittenMsg{Err: nil, key: settings.ReplayGainKey, value: settings.Value{Text: "off", Def: def, Default: false}})
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, "off", state.values.text(settings.ReplayGainKey))

	linked := []scrobble.Status{{Service: scrobble.Lastfm, User: "fm", Queued: 0, Linked: true}}

	_, ok = state.Update(LinksMsg{Err: nil, statuses: linked})
	assert.True(t, ok)
	assert.Equal(t, linked, state.links)

	_, ok = state.Update(LinksMsg{Err: errFake, statuses: nil})
	assert.True(t, ok)
	assert.Equal(t, linked, state.links, "a failed read keeps the links shown")

	state.desktop.done = false
	check := doctor.Check{Err: nil, Name: "desktop", Detail: designtest.BoardDesktop, Warn: ""}

	_, ok = state.Update(DesktopMsg{check: check})
	assert.True(t, ok)
	assert.True(t, state.desktop.done)
	assert.Equal(t, check, state.desktop.check)

	_, ok = state.Update(keptMsg{pick: state.kept})
	assert.False(t, ok, "a message the view did not ask for")
}
