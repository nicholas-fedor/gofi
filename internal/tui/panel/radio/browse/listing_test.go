// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package browse

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio/browse/filters"
)

// TestBrowseListing covers what the caller reads of Browse:
//   - whether it shows.
//   - whether its field or a picker's menu has the focus, which only counts while it shows.
//   - the station under the cursor once one has loaded.
//   - a nil Browse, as a model without a directory leaves it, that never shows.
func TestBrowseListing(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)

	_, ok := r.bs.Station()
	assert.False(t, ok, "no station has loaded")

	r.bs.filters.Open(filters.PickCodec)
	r.bs.typing = true
	assert.False(t, r.bs.Showing())
	assert.False(t, r.bs.Typing(), "a closed Browse takes no keys")
	assert.False(t, r.bs.Picking())

	settle(t, r.bs, r.bs.Open())
	r.bs.filters.Open(filters.PickCodec)
	r.bs.typing = true
	assert.True(t, r.bs.Showing())
	assert.True(t, r.bs.Typing())
	assert.True(t, r.bs.Picking())

	found, ok := r.bs.Station()
	require.True(t, ok)
	assert.Equal(t, radio.BrowseStations()[0].Name, found.Name)

	var none *Browser

	assert.False(t, none.Showing())
	assert.False(t, none.Typing())
	assert.False(t, none.Picking())
}
