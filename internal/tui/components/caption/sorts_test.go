// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package caption

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// TestSortName covers the name of each order, as the sort menu boards list them, and an order no
// board names, which shows as the order names itself.
func TestSortName(t *testing.T) {
	t.Parallel()

	names := make([]string, 0, len(catalog.AlbumSorts()))
	for _, order := range catalog.AlbumSorts() {
		names = append(names, SortName(order))
	}

	assert.Equal(t, []string{"Recently added", "Name", "Artist", "Year", "Most played", "Random"}, names)
	assert.Equal(t, "AlbumSort(99)", SortName(catalog.AlbumSort(99)))
}
