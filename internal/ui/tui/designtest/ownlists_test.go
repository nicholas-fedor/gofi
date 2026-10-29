// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"testing"

	"github.com/nicholas-fedor/gofi/internal/library/availability"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
)

// TestOwnLists covers the boards of gofi's own lists. The built-in lists come first and Late Night
// is under the cursor. Late Night's entries have Glory Box's server gone and Dissolved Girl third.
// It also covers the playback state that plays from Late Night.
func TestOwnLists(t *testing.T) {
	t.Parallel()

	rows := OwnPlaylistRows()
	require.Len(t, rows, OwnRows)
	assert.Equal(t, []string{library.FavoritesRef, library.RecentRef}, []string{rows[0].Ref, rows[1].Ref})
	assert.Equal(t, library.Ref(LateNightID), rows[OwnCursor].Ref)

	entries := LateNightEntries()
	require.Len(t, entries, LateNightTracks)
	assert.Equal(t, availability.SourceGone, entries[4].Availability)
	assert.Equal(t, LikedTracks()[PlayingVideo].Ref, entries[2].Item.Ref)

	for _, entry := range LateNightPlayback().Queue {
		assert.Equal(t, playlists.Origin(LateNightID), entry.Item.From)
	}
}
