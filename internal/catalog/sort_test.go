// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestSupportedSort covers an order the source offers being kept, and any other order, or any
// order of a source that offers none, falling back to recently added.
func TestSupportedSort(t *testing.T) {
	t.Parallel()

	offered := []AlbumSort{SortAdded, SortName, SortYear}

	// tests lists each chosen order with the order listed.
	tests := []struct {
		// name names the case.
		name string
		// offered is the orders the source offers.
		offered []AlbumSort
		// chosen is the order asked for.
		chosen AlbumSort
		// want is the order listed.
		want AlbumSort
	}{
		{name: "offered", offered: offered, chosen: SortYear, want: SortYear},
		{name: "not offered", offered: offered, chosen: SortPlays, want: SortAdded},
		{name: "none offered", offered: nil, chosen: SortName, want: SortAdded},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, SupportedSort(tt.offered, tt.chosen))
		})
	}
}
