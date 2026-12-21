// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// TestColumnOrders covers the playlists table's titles that name an order. Those are Playlist, by
// name, and the count, the most first.
//
// The title the listing is ordered by carries an arrow, and a click on a title lists in its order or runs
// the order in use the other way.
func TestColumnOrders(t *testing.T) {
	t.Parallel()

	own := ownLister()
	ownSrc := ownSource(own)
	ownSrc.Sorts = []catalog.PlaylistSort{
		catalog.PlaylistAdded, catalog.PlaylistName, catalog.PlaylistChanged, catalog.PlaylistTracks,
	}

	r := newRig(t, ownLibrary(), ownSrc)
	r.open(t)

	header := func() string { return strings.Split(drawnDetail(t, r), "\n")[1] }
	assert.NotContains(t, header(), "↑", "no column names the order by when each was added")

	settle(t, r.s, r.s.sortBy(catalog.PlaylistName))
	assert.Contains(t, header(), "Playlist↑")

	cmd, took := r.s.Click(columnZone{Order: catalog.PlaylistTracks})
	require.True(t, took)
	settle(t, r.s, cmd)
	assert.Equal(t, catalog.PlaylistTracks, lastSort(t, own))
	assert.Contains(t, header(), "↓Tracks", "the most first")

	cmd, _ = r.s.Click(columnZone{Order: catalog.PlaylistTracks})
	settle(t, r.s, cmd)
	assert.True(t, own.Pages[len(own.Pages)-1].Reversed)
	assert.Contains(t, header(), "↑Tracks", "the fewest first")
}
