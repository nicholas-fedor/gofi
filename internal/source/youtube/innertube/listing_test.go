// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package innertube

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestCount covers how many videos a playlist's badge says it has.
func TestCount(t *testing.T) {
	t.Parallel()

	for badge, want := range map[string]int{
		"12 videos": 12, "1 video": 1, "1,204 videos": 1204, "Mix": 0, "No videos": 0, "": 0,
	} {
		assert.Equal(t, want, count(badge), badge)
	}
}

// TestGather covers reading the pages of a listing. It stops at the limit, at the last page, and at a
// page without entries that still leads on.
func TestGather(t *testing.T) {
	t.Parallel()

	errPage := errors.New("page failed")

	// Each page maps to its entries and the token of the next one.
	type page struct {
		entries []int
		next    string
	}

	for name, tt := range map[string]struct {
		pages map[string]page
		limit int
		want  []int
		err   error
	}{
		"last page":  {pages: map[string]page{"": {[]int{1, 2}, "b"}, "b": {[]int{3}, ""}}, limit: 9, want: []int{1, 2, 3}, err: nil},
		"limit":      {pages: map[string]page{"": {[]int{1, 2}, "b"}, "b": {[]int{3, 4}, "c"}}, limit: 3, want: []int{1, 2, 3}, err: nil},
		"empty page": {pages: map[string]page{"": {[]int{1}, "b"}, "b": {nil, "b"}}, limit: 9, want: []int{1}, err: nil},
		"nothing":    {pages: map[string]page{"": {nil, "b"}}, limit: 9, want: nil, err: errUnreadable},
		"failure":    {pages: map[string]page{"": {[]int{1}, "b"}}, limit: 9, want: nil, err: errPage},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			found, err := gather(&request{}, tt.limit, func(ask *request) ([]int, *request, error) {
				one, ok := tt.pages[ask.Continuation]
				if !ok {
					return nil, nil, errPage
				}

				return one.entries, nextPage(one.next), nil
			})

			require.ErrorIs(t, err, tt.err)
			assert.Equal(t, tt.want, found)
		})
	}
}

// TestVideoRendererUnnamed covers a video that lacks its ID or its title, which the listings leave out.
func TestVideoRendererUnnamed(t *testing.T) {
	t.Parallel()

	var bare videoRenderer

	bare.VideoID = testVideo

	_, ok := bare.video()
	assert.False(t, ok)

	bare.VideoID, bare.Title.SimpleText = "", "Night Drive"

	_, ok = bare.video()
	assert.False(t, ok)
}
