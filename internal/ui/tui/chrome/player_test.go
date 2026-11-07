// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package chrome

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestPlayerZones covers the zones the players mark their parts with, each carrying what its
// click acts on.
func TestPlayerZones(t *testing.T) {
	t.Parallel()

	zones := PlayerZones()

	assert.Equal(t, TransportZone{Key: "n"}, zones.Control("n"))
	assert.Equal(t, VolumeZone{}, zones.Volume)
	assert.Equal(t, SeekZone{}, zones.Seek)
	assert.Equal(t, NowViewZone{}, zones.NowView)
	assert.Equal(t, QueueViewZone{}, zones.QueueView)
	assert.Equal(t, UpNextRowZone{Index: 2}, zones.UpNextRow(2))
	assert.Equal(t, UpNextPanelZone{ID: 7, Rows: 25}, zones.UpNextEntry(7, 25))
}
