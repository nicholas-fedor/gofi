// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// TestAlbumOrderBy covers each supported order, either way, ending with a stable album order, and
// the refusal, which includes the name of the order it cannot list in.
func TestAlbumOrderBy(t *testing.T) {
	t.Parallel()

	for _, sort := range AlbumOrders() {
		order, err := AlbumOrderBy(&catalog.AlbumQuery{
			Artist: "", Genre: "", Decade: 0, Offset: 0, Limit: 1, Sort: sort, Reversed: false,
		})
		require.NoError(t, err, sort.String())
		assert.True(t, strings.HasSuffix(order, artistOrder) || strings.HasSuffix(order, nameOrder), sort.String())

		backward, err := AlbumOrderBy(&catalog.AlbumQuery{
			Artist: "", Genre: "", Decade: 0, Offset: 0, Limit: 1, Sort: sort, Reversed: true,
		})
		require.NoError(t, err, sort.String())
		assert.NotEqual(t, order, backward, sort.String())
	}

	_, err := AlbumOrderBy(&catalog.AlbumQuery{
		Artist: "", Genre: "", Decade: 0, Offset: 0, Limit: 1, Sort: catalog.SortPlays, Reversed: true,
	})
	require.ErrorIs(t, err, catalog.ErrUnsupportedSort)
	assert.ErrorContains(t, err, "plays")
}
