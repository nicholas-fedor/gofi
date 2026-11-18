// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobbling

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	settingstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// TestUpdate covers the links landing in the section, and a failed read keeping the links shown.
//
// A change of the links made elsewhere reads them again, and a message the section did not ask for
// is left alone.
func TestUpdate(t *testing.T) {
	t.Parallel()

	state := boardSection(t)
	linked := []scrobble.Status{{Service: scrobble.Lastfm, User: "fm", Queued: 0, Linked: true}}

	cmd, ok := state.Update(LinksMsg{Err: nil, statuses: linked})
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, linked, state.links)

	_, ok = state.Update(LinksMsg{Err: errFake, statuses: nil})
	assert.True(t, ok)
	assert.Equal(t, linked, state.links, "a failed read keeps the links shown")

	cmd, ok = state.Update(ask.ScrobbleChangedMsg{})
	assert.True(t, ok)
	assert.Nil(t, cmd, "nothing to read the links with")

	state.deps.Links = &settingstest.ScrobbleLinks{Statuses: nil, Err: nil}

	for _, msg := range []any{ask.ScrobbleChangedMsg{}, ask.LinkedMsg{}} {
		cmd, ok = state.Update(msg)
		require.True(t, ok, "%T", msg)

		_, read := cmd().(LinksMsg)
		assert.True(t, read, "%T reads the links again", msg)
	}

	_, ok = state.Update(struct{}{})
	assert.False(t, ok, "a message the section did not ask for")
}
