// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestKeeper covers the keeper of the favorites for the commands: an add and a remove that go
// through each tell of themselves once, and a refused add tells nothing.
func TestKeeper(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	told := 0
	favs := NewKeeper(testLibrary(t), func() { told++ })

	item := song("Angel")

	fav, err := FromItem(&item, KindAlbum)
	require.NoError(t, err)

	added, err := favs.Add(ctx, &fav)
	require.NoError(t, err)
	assert.True(t, added)

	removed, err := favs.Remove(ctx, fav.Key())
	require.NoError(t, err)
	assert.True(t, removed)
	assert.Equal(t, 2, told)

	_, err = favs.Add(ctx, &Favorite{Kind: KindAlbum})
	require.Error(t, err)
	assert.Equal(t, 2, told, "a refused change tells nothing")
}
