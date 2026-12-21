// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
)

// TestDetailFixtures covers the album detail board's album, tracks, panel, and playback state.
func TestDetailFixtures(t *testing.T) {
	t.Parallel()

	album := DetailAlbum()
	tracks := DetailTracks()

	assert.Equal(t, "Mezzanine", album.Title)
	require.Len(t, tracks, album.Tracks)
	assert.Equal(t, "mezzanine/06", tracks[5].Ref)
	assert.Equal(t, 96, DetailPanel().Width)

	st := DetailPlayback(designtest.ServerKey)
	item, ok := st.NowPlaying()
	require.True(t, ok)
	assert.Equal(t, "Dissolved Girl", item.Title)
	assert.Equal(t, designtest.ServerKey, item.Source)
}
