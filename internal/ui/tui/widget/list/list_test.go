// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package list

import (
	"context"
	"errors"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// testMsg is a view's own message of a page of numbers.
type testMsg struct {
	PageMsg[int]
}

// errPage is the failure of a page that does not load.
var errPage = errors.New("page failed")

// numbers returns a pager over the numbers 0 to total-1, which records the offsets asked.
//
// Parameters:
//   - total: how many numbers the listing holds.
//   - asked: receives the offset of each page asked.
//
// Returns:
//   - Pager[int]: the pager.
func numbers(total int, asked *[]int) Pager[int] {
	return func(_ context.Context, offset, limit int) (media.Page[int], error) {
		*asked = append(*asked, offset)

		items := make([]int, 0, limit)
		for i := offset; i < min(offset+limit, total); i++ {
			items = append(items, i)
		}

		return media.Page[int]{Items: items, Total: total}, nil
	}
}

// newList returns a list of the numbers wrapped in testMsg, listing source a in generation 1 with
// rows shown at once.
//
// Parameters:
//   - total: how many numbers the listing holds.
//   - rows: how many rows show at once.
//   - asked: receives the offset of each page asked.
//
// Returns:
//   - *List[int]: the list.
func newList(total, rows int, asked *[]int) *List[int] {
	l := New(func(page PageMsg[int]) tea.Msg { return testMsg{PageMsg: page} })
	l.Reset("a", 1, numbers(total, asked))
	l.Resize(rows)

	return l
}

// landAll runs cmd and the commands the pages it delivers start, landing each page in l under
// generation gen, until none is left.
//
// Parameters:
//   - t: the test.
//   - l: the list.
//   - gen: the current generation.
//   - cmd: the first command.
func landAll(t *testing.T, l *List[int], gen uint64, cmd tea.Cmd) {
	t.Helper()

	pending := []tea.Cmd{cmd}
	for len(pending) > 0 {
		next := pending[0]
		pending = pending[1:]

		if next == nil {
			continue
		}

		switch msg := next().(type) {
		case tea.BatchMsg:
			pending = append(pending, msg...)
		case testMsg:
			require.True(t, l.Land(&msg.PageMsg, gen))
			pending = append(pending, l.Load(t.Context(), gen))
		default:
			require.Failf(t, "unexpected message", "%T", msg)
		}
	}
}

// TestNew covers a list before any reset: it lists nothing, asks for nothing and drops every
// page.
func TestNew(t *testing.T) {
	t.Parallel()

	l := New(func(page PageMsg[int]) tea.Msg { return testMsg{PageMsg: page} })

	assert.False(t, l.Lists())
	assert.Zero(t, l.Gen())
	assert.Empty(t, l.Key())
	assert.Nil(t, l.Load(t.Context(), 0))
	assert.False(t, l.Land(&PageMsg[int]{Err: nil, Key: "", Page: media.Page[int]{}, Index: 0, Gen: 0}, 0))

	_, ok := l.Focused()
	assert.False(t, ok)
}

// TestLoad covers asking for the pages around the cursor in the view's own message, and asking
// for nothing in a generation other than the listing's.
func TestLoad(t *testing.T) {
	t.Parallel()

	var asked []int

	l := newList(250, 10, &asked)

	assert.Nil(t, l.Load(t.Context(), 2), "a newer generation than the listing's asks for nothing")

	landAll(t, l, 1, l.Load(t.Context(), 1))
	assert.Equal(t, []int{0}, asked, "the first page holds the rows around the cursor")
	assert.Equal(t, "250", l.Count())
	assert.Len(t, slices.Collect(l.All()), 100, "only the first page loaded")

	first, ok := l.Focused()
	require.True(t, ok)
	assert.Zero(t, first)
}

// TestLand covers a page landing: one of another source or generation is dropped, a failure
// marks the listing failed, and a loaded page keeps the cursor within the rows known.
func TestLand(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// name names the case.
		name string
		// msg is the page that lands.
		msg PageMsg[int]
		// gen is the current generation.
		gen uint64
		// want reports whether the page is the listing's.
		want bool
	}{
		{name: "other source", msg: PageMsg[int]{Key: "b", Gen: 1}, gen: 1, want: false},
		{name: "older generation", msg: PageMsg[int]{Key: "a", Gen: 1}, gen: 2, want: false},
		{name: "page of another listing", msg: PageMsg[int]{Key: "a", Gen: 0}, gen: 0, want: false},
		{name: "failed", msg: PageMsg[int]{Err: errPage, Key: "a", Gen: 1}, gen: 1, want: true},
		{name: "loaded", msg: PageMsg[int]{Key: "a", Page: media.Page[int]{Items: []int{7}, Total: 1}, Gen: 1}, gen: 1, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var asked []int

			l := newList(1, 10, &asked)
			_ = l.Load(t.Context(), 1)

			assert.Equal(t, tt.want, l.Land(&tt.msg, tt.gen))
		})
	}
}

// TestMove covers the list keys moving the cursor within the rows known and scrolling to show
// it, a click pointing it at a row, and a resize keeping it in view.
func TestMove(t *testing.T) {
	t.Parallel()

	var asked []int

	l := newList(250, 10, &asked)
	landAll(t, l, 1, l.Load(t.Context(), 1))

	l.Move("j")
	assert.Equal(t, 1, l.Cursor())

	for range 3 {
		l.Move("pgdown")
		landAll(t, l, 1, l.Load(t.Context(), 1))
	}

	assert.Equal(t, 31, l.Cursor())
	assert.Equal(t, paging.Position{Cursor: 31, Offset: 22}, l.Position())
	assert.Equal(t, paging.Position{Cursor: 31, Offset: 27}, l.Visible(5), "a smaller panel scrolls further")

	l.Point(25)
	assert.Equal(t, paging.Position{Cursor: 25, Offset: 22}, l.Position(), "a click keeps the rows that show")

	l.Resize(3)
	assert.Equal(t, paging.Position{Cursor: 25, Offset: 23}, l.Position())

	l.Move("G")
	landAll(t, l, 1, l.Load(t.Context(), 1))
	assert.Equal(t, 249, l.Cursor())
	assert.Equal(t, []int{0, 100, 200}, asked)

	row, ok := l.Row(249)
	require.True(t, ok)
	assert.Equal(t, 249, row)
}

// TestReset covers a new listing emptying the rows and putting the cursor on the first, and a
// reset to a source that lists nothing.
func TestReset(t *testing.T) {
	t.Parallel()

	var asked []int

	l := newList(250, 10, &asked)
	landAll(t, l, 1, l.Load(t.Context(), 1))
	l.Move("j")

	l.Reset("b", 2, nil)

	assert.False(t, l.Lists())
	assert.Equal(t, "b", l.Key())
	assert.Equal(t, uint64(2), l.Gen())
	assert.Zero(t, l.Cursor())
	assert.Empty(t, l.Count())
	assert.Nil(t, l.Load(t.Context(), 2))
	assert.Empty(t, slices.Collect(l.All()), "no rows are left")
}
