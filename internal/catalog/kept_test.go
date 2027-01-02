// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// errKept is the failure the tests' reads report.
var errKept = errors.New("kept: read failed")

// TestKeptPage covers the pages of a kept listing:
//   - a listing is read once and its pages are cut from it, each a copy.
//   - a page past the end has no rows and still counts the listing.
//   - the 2 listings last asked for are kept, and a third drops the one asked for longest ago.
//   - a new version reads every listing again.
//   - a failure of the version or of the read comes back, and keeps nothing.
func TestKeptPage(t *testing.T) {
	t.Parallel()

	var (
		kept    Kept[int64, string, int]
		reads   = map[string]int{}
		version int64
	)

	at := func() (int64, error) { return version, nil }
	read := func(key string, rows ...int) func() ([]int, error) {
		return func() ([]int, error) {
			reads[key]++

			return rows, nil
		}
	}

	page, total, err := kept.Page(at, "a", 1, 2, read("a", 10, 11, 12, 13))
	require.NoError(t, err)
	assert.Equal(t, []int{11, 12}, page)
	assert.Equal(t, 4, total)

	page[0] = 99

	page, total, err = kept.Page(at, "a", 0, 10, read("a"))
	require.NoError(t, err)
	assert.Equal(t, []int{10, 11, 12, 13}, page, "the kept rows are the caller's to keep, not to change")
	assert.Equal(t, 4, total)
	assert.Equal(t, 1, reads["a"], "the listing is read once")

	page, total, err = kept.Page(at, "a", 9, 2, read("a"))
	require.NoError(t, err)
	assert.Empty(t, page, "a page past the end")
	assert.Equal(t, 4, total)

	_, _, err = kept.Page(at, "b", 0, 1, read("b", 1))
	require.NoError(t, err)
	_, _, err = kept.Page(at, "a", 0, 1, read("a"))
	require.NoError(t, err)
	_, _, err = kept.Page(at, "c", 0, 1, read("c", 1))
	require.NoError(t, err)
	_, _, err = kept.Page(at, "a", 0, 1, read("a"))
	require.NoError(t, err)
	assert.Equal(t, 1, reads["a"], "the listing asked for latest stays kept")

	_, _, err = kept.Page(at, "b", 0, 1, read("b", 1))
	require.NoError(t, err)
	assert.Equal(t, 2, reads["b"], "the listing asked for longest ago was dropped")

	version++

	_, _, err = kept.Page(at, "a", 0, 1, read("a", 20))
	require.NoError(t, err)
	assert.Equal(t, 2, reads["a"], "a new version reads the listing again")

	_, _, err = kept.Page(func() (int64, error) { return 0, errKept }, "a", 0, 1, read("a"))
	require.ErrorIs(t, err, errKept)

	_, _, err = kept.Page(at, "d", 0, 1, func() ([]int, error) { return nil, errKept })
	require.ErrorIs(t, err, errKept)

	_, _, err = kept.Page(at, "d", 0, 1, read("d", 1))
	require.NoError(t, err)
	assert.Equal(t, 1, reads["d"], "a failed read keeps nothing")
}
