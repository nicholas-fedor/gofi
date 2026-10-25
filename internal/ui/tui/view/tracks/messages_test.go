// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tracks

import (
	"bytes"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// TestUpdate covers the view taking in its own pages, with the count of a listing whose total is
// known kept as the source's track count, and leaving every other message to the caller.
func TestUpdate(t *testing.T) {
	t.Parallel()

	browser := listingTracks(t, sources.LocalKey, 3, 3)
	state, lineup, _ := newTestTracks(t, boardRows, &bytes.Buffer{}, trackSource(sources.LocalKey, localName, browser))

	require.NotNil(t, openActive(state))

	page := media.Page[media.Track]{Items: designtest.TrackListing(sources.LocalKey, 3), Total: 3}
	cmd, ok := state.Update(pageMsg{err: nil, key: sources.LocalKey, page: page, index: 0, gen: 1})
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, "Track 0", firstTrackRow(t, state))
	assert.Equal(t, map[string]int{sources.LocalKey: 3}, lineup.tallies)

	_, ok = state.Update(tea.WindowSizeMsg{Width: 1, Height: 1})
	assert.False(t, ok, "other messages are not the view's")
}
