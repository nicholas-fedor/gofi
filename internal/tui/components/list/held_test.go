// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package list

import (
	"context"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// TestRefresh covers a listing that loads again in place after its rows changed behind the view:
//   - the rows empty, the picked rows drop, and the cursor and the window stay.
//   - the cursor goes back to its row once that row loads, wherever it moved to nearby.
//   - a row that is gone is given up on once every page around the cursor has loaded.
//   - a key or a click that moves the cursor, a failed page and a new listing end the wait.
//   - a cursor on no loaded row waits for none.
func TestRefresh(t *testing.T) {
	t.Parallel()

	var asked []int

	same := func(held, row *int) bool { return *held == *row }

	l := newList(250, 10, &asked)
	landAll(t, l, 1, l.Load(t.Context(), 1))

	for range 4 {
		l.Move("pgdown")
	}

	l.SelectKey("t")
	require.Equal(t, 40, l.Cursor())

	// The listing's own rows now follow three new ones, which puts the row 40 at 43.
	shifted := func(_ context.Context, offset, limit int) (catalog.Page[int], error) {
		items := make([]int, 0, limit)
		for i := offset; i < min(offset+limit, 253); i++ {
			items = append(items, i-3)
		}

		return catalog.Page[int]{Items: items, Total: 253}, nil
	}

	l.Refresh(2, same)
	assert.True(t, l.Holding())
	assert.Empty(t, slices.Collect(l.All()), "the rows empty")
	assert.Empty(t, l.Picked(), "the picked rows drop")
	assert.Equal(t, 40, l.Cursor(), "the cursor stays")
	assert.Equal(t, uint64(2), l.Gen())

	l.Follow("a", 2, shifted, catalog.Paging{})
	landAll(t, l, 2, l.Load(t.Context(), 2))

	row, ok := l.Focused()
	require.True(t, ok)
	assert.Equal(t, 43, l.Cursor())
	assert.Equal(t, 40, row, "the cursor is back on its row")
	assert.False(t, l.Holding())

	gone := func(_ context.Context, offset, limit int) (catalog.Page[int], error) {
		items := make([]int, 0, limit)
		for i := offset; i < min(offset+limit, 250); i++ {
			items = append(items, i+1000)
		}

		return catalog.Page[int]{Items: items, Total: 250}, nil
	}

	l.Refresh(3, same)
	l.Follow("a", 3, gone, catalog.Paging{})
	landAll(t, l, 3, l.Load(t.Context(), 3))
	assert.Equal(t, 43, l.Cursor(), "a row that is gone leaves the cursor where it is")
	assert.False(t, l.Holding())

	for name, end := range map[string]func(){
		"a key":         func() { l.Move("j") },
		"a click":       func() { l.Point(3) },
		"a new listing": func() { l.Reset("a", 4, gone, catalog.Paging{}) },
		"a failed page": func() {
			require.True(t, l.Land(&PageMsg[int]{
				Err: errPage, Key: "a", Page: catalog.Page[int]{}, Index: 0, Gen: 4, Run: l.Run(),
			}, 4))
		},
	} {
		l.Reset("a", 4, gone, catalog.Paging{})
		landAll(t, l, 4, l.Load(t.Context(), 4))
		l.Refresh(4, same)
		require.True(t, l.Holding(), name)

		end()
		assert.False(t, l.Holding(), name)
	}

	l.Reset("a", 5, gone, catalog.Paging{})
	l.Refresh(5, same)
	assert.False(t, l.Holding(), "no row is under the cursor")
}
