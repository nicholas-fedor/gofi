// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package list

import (
	"context"
	"errors"
	"math"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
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
	return func(_ context.Context, offset, limit int) (catalog.Page[int], error) {
		*asked = append(*asked, offset)

		items := make([]int, 0, limit)
		for i := offset; i < min(offset+limit, total); i++ {
			items = append(items, i)
		}

		return catalog.Page[int]{Items: items, Total: total}, nil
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
	l.Reset("a", 1, numbers(total, asked), catalog.Paging{Rows: 0, Local: false})
	l.Resize(rows)

	return l
}

// landAll runs a command and the commands the pages it delivers start until none is left. It
// passes each page to the list under the current generation.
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

// TestNew covers a list before any reset, which lists nothing, asks for nothing, and drops every
// page.
func TestNew(t *testing.T) {
	t.Parallel()

	l := New(func(page PageMsg[int]) tea.Msg { return testMsg{PageMsg: page} })

	assert.False(t, l.Lists())
	assert.Zero(t, l.Gen())
	assert.Empty(t, l.Key())
	assert.Nil(t, l.Load(t.Context(), 0))
	assert.False(t, l.Land(&PageMsg[int]{Err: nil, Key: "", Page: catalog.Page[int]{}, Index: 0, Gen: 0}, 0))

	_, ok := l.Focused()
	assert.False(t, ok)
}

// TestLoad covers asking for the pages around the cursor in the view's own message, and for no
// others, and asking for nothing in a generation other than the listing's.
func TestLoad(t *testing.T) {
	t.Parallel()

	var asked []int

	l := newList(250, 10, &asked)

	assert.Nil(t, l.Load(t.Context(), 2), "a newer generation than the listing's asks for nothing")

	landAll(t, l, 1, l.Load(t.Context(), 1))
	assert.Equal(t, []int{0}, asked, "the first page holds the rows around the cursor")
	assert.Equal(t, "250", l.Count())
	assert.Len(t, slices.Collect(l.All()), 100, "the rows away from the cursor wait until it nears them")

	first, ok := l.Focused()
	require.True(t, ok)
	assert.Zero(t, first)
}

// TestLoadFreeWindow covers the pages a list that loads on demand gets while a scrollbar or the
// wheel has moved its window away from the cursor, those around the window, the window's own page
// first, so the rows that show load.
func TestLoadFreeWindow(t *testing.T) {
	t.Parallel()

	var asked []int

	l := New(func(page PageMsg[int]) tea.Msg { return testMsg{PageMsg: page} })
	l.Reset("a", 1, numbers(1000, &asked), catalog.Paging{})
	l.Resize(10)
	landAll(t, l, 1, l.Load(t.Context(), 1))
	require.Equal(t, []int{0}, asked)

	l.ScrollTo(700, 10)
	landAll(t, l, 1, l.Load(t.Context(), 1))
	assert.Equal(t, []int{0, 700, 600}, asked, "the pages around rows 700 to 709")

	row, ok := l.Row(705)
	require.True(t, ok, "a row of the window loaded")
	assert.Equal(t, 705, row)
	assert.Zero(t, l.Cursor(), "the cursor stays on its row")
}

// TestNear covers the rows a view looks up. Those are the loaded rows within one window and 50 rows
// of the cursor, or of the window once a scrollbar moved it away, in listing order. Rows loaded
// further away are left out.
func TestNear(t *testing.T) {
	t.Parallel()

	var asked []int

	l := New(func(page PageMsg[int]) tea.Msg { return testMsg{PageMsg: page} })
	l.Reset("a", 1, numbers(1000, &asked), catalog.Paging{Rows: 0, Local: true})
	l.Resize(10)
	landAll(t, l, 1, l.Load(t.Context(), 1))

	near := slices.Collect(l.Near())
	require.Len(t, near, 61, "rows 0 to 60, around the cursor on row 0")
	assert.Equal(t, 60, near[60])

	l.ScrollTo(700, 10)
	landAll(t, l, 1, l.Load(t.Context(), 1))

	near = slices.Collect(l.Near())
	require.Len(t, near, 121, "rows 640 to 760, around the window")
	assert.Equal(t, 640, near[0])
	assert.Equal(t, 760, near[120])
	assert.NotContains(t, near, 0, "the first page loaded, but lies far from the window")
}

// TestLoadFor covers when a list loads the window a scrollbar asked for. A list whose source
// answers at once loads as the thumb moves. Any other list loads on a press or once the thumb
// rests, and not while the thumb moves.
func TestLoadFor(t *testing.T) {
	t.Parallel()

	loads := 0
	load := func() tea.Cmd {
		loads++

		return func() tea.Msg { return nil }
	}

	moving := scrollbar.To{ID: nil, First: 0, Visible: 10, Moving: true}
	resting := scrollbar.To{ID: nil, First: 0, Visible: 10, Moving: false}

	var asked []int

	waits := New(func(page PageMsg[int]) tea.Msg { return testMsg{PageMsg: page} })
	waits.Reset("a", 1, numbers(1000, &asked), catalog.Paging{Rows: 0, Local: false})

	assert.Nil(t, waits.LoadFor(moving, load))
	assert.Zero(t, loads, "a moving thumb loads nothing from a source that takes a round trip")
	assert.NotNil(t, waits.LoadFor(resting, load))
	assert.Equal(t, 1, loads)

	local := New(func(page PageMsg[int]) tea.Msg { return testMsg{PageMsg: page} })
	local.Reset("a", 1, numbers(1000, &asked), catalog.Paging{Rows: 0, Local: true})

	assert.NotNil(t, local.LoadFor(moving, load))
	assert.Equal(t, 2, loads, "a local list loads as the thumb moves")
}

// TestPaging covers how a source's listings load:
//   - a source's page size asks for pages of that many rows, and only around what shows.
//   - a source that gives no size loads pages of 100 rows.
//   - following a source that pages otherwise empties the rows.
func TestPaging(t *testing.T) {
	t.Parallel()

	var asked []int

	l := New(func(page PageMsg[int]) tea.Msg { return testMsg{PageMsg: page} })
	l.Reset("a", 1, numbers(1500, &asked), catalog.Paging{Rows: 500, Local: false})
	l.Resize(10)
	landAll(t, l, 1, l.Load(t.Context(), 1))
	assert.Equal(t, []int{0}, asked, "the page around what shows alone")
	assert.Len(t, slices.Collect(l.All()), 500, "a page of 500 rows")

	asked = nil
	l.Reset("c", 1, numbers(1500, &asked), catalog.Paging{})
	landAll(t, l, 1, l.Load(t.Context(), 1))
	assert.Equal(t, []int{0}, asked)
	assert.Len(t, slices.Collect(l.All()), 100, "pages of 100 rows")

	l.Follow("c", 1, numbers(1500, &asked), catalog.Paging{Rows: 500, Local: false})
	assert.Empty(t, slices.Collect(l.All()), "pages of another size empty the rows")
}

// TestLand covers a page landing:
//   - one of another source or generation is dropped.
//   - a failure marks the listing failed.
//   - a loaded page keeps the cursor within the rows known.
func TestLand(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// name names the case.
		name string
		// msg is the page that arrives.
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
		{name: "loaded", msg: PageMsg[int]{Key: "a", Page: catalog.Page[int]{Items: []int{7}, Total: 1}, Gen: 1}, gen: 1, want: true},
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

// TestReset covers a new listing emptying the rows and putting the cursor on the first, and a
// reset to a source that lists nothing.
func TestReset(t *testing.T) {
	t.Parallel()

	var asked []int

	l := newList(250, 10, &asked)
	landAll(t, l, 1, l.Load(t.Context(), 1))
	l.Move("j")

	l.Reset("b", 2, nil, catalog.Paging{})

	assert.False(t, l.Lists())
	assert.Equal(t, "b", l.Key())
	assert.Equal(t, uint64(2), l.Gen())
	assert.Zero(t, l.Cursor())
	assert.Empty(t, l.Count())
	assert.Nil(t, l.Load(t.Context(), 2))
	assert.Empty(t, slices.Collect(l.All()), "no rows are left")
}

// TestFollow covers a listing that lives across generations:
//   - following the next generation keeps its rows and its cursor.
//   - a page asked under the old generation is dropped.
//   - a clear empties the rows and keeps the cursor.
//   - the accessors read the loaded rows, the pages in flight, and the failure.
func TestFollow(t *testing.T) {
	t.Parallel()

	var asked []int

	l := newList(250, 10, &asked)
	landAll(t, l, 1, l.Load(t.Context(), 1))
	l.Point(5)

	stale := l.Load(t.Context(), 1)

	l.Follow("a", 2, numbers(250, &asked), catalog.Paging{Rows: 0, Local: false})
	assert.Equal(t, 5, l.Cursor(), "following keeps the cursor")
	assert.Equal(t, uint64(2), l.Gen())

	row, ok := l.Row(5)
	require.True(t, ok, "following keeps the rows")
	assert.Equal(t, 5, row)

	index, ok := l.Find(func(n *int) bool { return *n == 42 })
	require.True(t, ok)
	assert.Equal(t, 42, index)

	assert.Nil(t, stale, "nothing was missing in the old generation")
	assert.False(t, l.Land(&PageMsg[int]{Err: nil, Key: "a", Page: catalog.Page[int]{}, Index: 1, Gen: 1}, 2),
		"a page of the old generation is dropped")

	l.Window.Reset()
	assert.Equal(t, 5, l.Cursor(), "resetting the window keeps the cursor")
	assert.True(t, l.Idle())

	_, ok = l.Row(5)
	assert.False(t, ok, "resetting the window empties the rows")

	cmd := l.LoadAround(t.Context(), 2, 3)
	require.NotNil(t, cmd)
	assert.False(t, l.Idle(), "the page asked for is in flight")
	assert.Equal(t, math.MaxInt, l.Bound(), "no bound while the total is unknown")

	l.Land(&PageMsg[int]{Err: errPage, Key: "a", Page: catalog.Page[int]{}, Index: 0, Gen: 2}, 2)
	require.ErrorIs(t, l.Err(), errPage)
}

// TestTrim covers a listing scrolled from end to end. The list keeps the rows within 5,000 of what
// shows, along with the cursor's rows and the rows the user picked, and drops the rest.
//
// A dropped row loads again once the list shows it, and the listing keeps its length.
func TestTrim(t *testing.T) {
	t.Parallel()

	var asked []int

	l := newList(100_000, 10, &asked)
	landAll(t, l, 1, l.Load(t.Context(), 1))

	l.Point(150)
	landAll(t, l, 1, l.Load(t.Context(), 1))
	l.SelectKey("t")

	l.ScrollTo(20_050, 10)
	landAll(t, l, 1, l.Load(t.Context(), 1))
	l.Point(20_050)
	landAll(t, l, 1, l.Load(t.Context(), 1))

	for first := 0; first < 100_000; first += 500 {
		l.ScrollTo(first, 10)
		landAll(t, l, 1, l.Load(t.Context(), 1))
	}

	assert.LessOrEqual(t, len(slices.Collect(l.All())), 2*keptRows+500, "about 5,000 rows on each side of what shows")
	assert.Equal(t, "100,000", l.Count())

	for row, kept := range map[int]bool{150: true, 20_050: true, 99_005: true, 50_000: false, 3_000: false} {
		_, ok := l.Row(row)
		assert.Equal(t, kept, ok, "row %d", row)
	}

	assert.Equal(t, []int{150}, l.Picked(), "the picked row stays loaded")

	l.ScrollTo(50_000, 10)
	landAll(t, l, 1, l.Load(t.Context(), 1))

	_, ok := l.Row(50_000)
	assert.True(t, ok, "a dropped row loads again once the list shows it")
}
