// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package list

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// TestRequests covers the pages a list asked for before its rows started over, as a view lists
// again in another order within one generation:
//   - their requests end, and those of the new listing run.
//   - a page of the listing before is dropped when it arrives, and one of the new listing is
//     taken.
//   - a listing that asked for no page starts over without counting a new one.
//   - following the same generation ends nothing, and following another one ends the requests.
func TestRequests(t *testing.T) {
	t.Parallel()

	var asked []context.Context

	pager := func(ctx context.Context, offset, limit int) (catalog.Page[int], error) {
		asked = append(asked, ctx)

		return catalog.Page[int]{Items: []int{offset}, Total: limit}, nil
	}

	l := New(func(page PageMsg[int]) tea.Msg { return testMsg{PageMsg: page} })
	l.Reset("a", 1, pager, catalog.Paging{})
	l.Reset("a", 1, pager, catalog.Paging{})
	l.Resize(10)
	assert.Zero(t, l.Run(), "a listing that asked for no page counts no new one")

	first, ok := l.Load(t.Context(), 1)().(testMsg)
	require.True(t, ok)
	require.Len(t, asked, 1)
	require.NoError(t, asked[0].Err())

	l.Follow("a", 1, pager, catalog.Paging{})
	require.NoError(t, asked[0].Err(), "the same generation ends nothing")

	l.Reset("a", 1, pager, catalog.Paging{})
	require.Error(t, asked[0].Err(), "the listing before ends its requests")
	assert.Equal(t, uint64(1), l.Run())
	assert.False(t, l.Land(&first.PageMsg, 1), "a page of the listing before is dropped")

	second, ok := l.Load(t.Context(), 1)().(testMsg)
	require.True(t, ok)
	require.Len(t, asked, 2)
	require.NoError(t, asked[1].Err())
	assert.True(t, l.Land(&second.PageMsg, 1))

	l.Refresh(1, func(held, row *int) bool { return *held == *row })
	require.Error(t, asked[1].Err(), "a refresh in place ends them too")
	assert.Equal(t, uint64(2), l.Run())

	third, ok := l.Load(t.Context(), 1)().(testMsg)
	require.True(t, ok)
	require.NoError(t, asked[2].Err())

	l.Follow("a", 2, pager, catalog.Paging{})
	require.Error(t, asked[2].Err(), "another generation ends the requests of the one before")
	assert.False(t, l.Land(&third.PageMsg, 2))
}
