// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scanner

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// TestRekey covers keying the index again under other articles.
//
// With none, a name without a sort tag sorts as it reads, and a sort tag still counts. A second
// pass under the same articles changes nothing. A scan under articles set with UseArticles keys new
// tracks by them.
func TestRekey(t *testing.T) {
	t.Parallel()

	db, root := sortLibrary(t)
	scan(t, db, root)

	changed, err := New(db).Rekey(t.Context(), nil)
	require.NoError(t, err)
	assert.Positive(t, changed)

	assert.Equal(t, []string{"", "", "", "", "The Long Day", "The Band", "A Night Out", "The Band"},
		sortColumns(t, db, "plain.flac"), "no article left to skip")
	assert.Equal(t, wantSorted()["tagged.flac"], sortColumns(t, db, "tagged.flac"), "the sort tags still win")

	again, err := New(db).Rekey(t.Context(), nil)
	require.NoError(t, err)
	assert.Zero(t, again, "nothing changes the second time")

	db2, root2 := sortLibrary(t)
	scanner := New(db2)
	scanner.UseArticles(func() catalog.Articles { return catalog.Articles{"A"} })

	_, err = scanner.Scan(t.Context(), []string{root2})
	require.NoError(t, err)
	assert.Equal(t, []string{"", "", "", "", "The Long Day", "The Band", "Night Out", "The Band"},
		sortColumns(t, db2, "plain.flac"), "only A is skipped")
}

// TestRekeyClosedStore covers a re-key of a store that is closed, which fails.
func TestRekeyClosedStore(t *testing.T) {
	t.Parallel()

	db, _ := newLibrary(t)
	require.NoError(t, db.Close())

	_, err := New(db).Rekey(t.Context(), nil)
	require.Error(t, err)
}
