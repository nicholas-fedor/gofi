// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package list

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
)

// testEnds are the ends of a test listing, each a row with one cell that names it.
var testEnds = Ends{
	Loading: table.Row{Cells: []string{"loading"}},
	Empty:   table.Row{Cells: []string{"empty"}},
	Failed:  table.Row{Cells: []string{"failed"}},
}

// numberRow returns the row of a number, with the number as its one cell.
//
// Parameters:
//   - n: the number.
//
// Returns:
//   - table.Row: the row.
func numberRow(n *int) table.Row {
	return table.Row{Cells: []string{strconv.Itoa(*n)}}
}

// cells returns the first cell of each row, or the pending mark for a pending row.
//
// Parameters:
//   - rows: the rows.
//
// Returns:
//   - []string: the cells.
func cells(rows []table.Row) []string {
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		// A row still loading has no values.
		first := ""
		if len(row.Cells) > 0 {
			first = row.Cells[0]
		}

		out = append(out, first)
	}

	return out
}

// TestRows covers the visible rows of a listing:
//   - the loaded rows.
//   - the rows still loading.
//   - the one row while nothing has loaded.
//   - the one row of a listing that holds nothing.
//   - the failed row in place of the first row that did not load.
//   - nothing past the end.
func TestRows(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// name names the case.
		name string
		// pages are the pages that land, by index.
		pages map[int]catalog.Page[int]
		// fail is the page that fails, or -1.
		fail int
		// first is the first visible row.
		first int
		// visible is how many rows fit.
		visible int
		// want are the first cells of the rows.
		want []string
	}{
		{name: "loading", pages: nil, fail: -1, first: 0, visible: 3, want: []string{"loading"}},
		{
			name: "empty", pages: map[int]catalog.Page[int]{0: {Items: nil, Total: 0}}, fail: -1, first: 0, visible: 3,
			want: []string{"empty"},
		},
		{
			name: "past the end", pages: map[int]catalog.Page[int]{0: {Items: []int{0, 1}, Total: 2}}, fail: -1,
			first: 0, visible: 4, want: []string{"0", "1"},
		},
		{
			name:  "still loading",
			pages: map[int]catalog.Page[int]{0: {Items: rowsUpTo(100), Total: catalog.TotalUnknown}}, fail: -1,
			first: 98, visible: 4, want: []string{"98", "99", "", ""},
		},
		{
			name:  "failed",
			pages: map[int]catalog.Page[int]{0: {Items: rowsUpTo(100), Total: catalog.TotalUnknown}}, fail: 1,
			first: 99, visible: 3, want: []string{"99", "failed"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var asked []int

			l := newList(500, 200, &asked)
			_ = l.Load(t.Context(), 1)

			for index, page := range tt.pages {
				l.Land(&PageMsg[int]{Err: nil, Key: "a", Page: page, Index: index, Gen: 1}, 1)
			}

			if tt.fail >= 0 {
				l.Land(&PageMsg[int]{Err: errPage, Key: "a", Page: catalog.Page[int]{}, Index: tt.fail, Gen: 1}, 1)
			}

			assert.Equal(t, tt.want, cells(l.Rows(tt.first, tt.visible, numberRow, &testEnds)))
		})
	}
}

// rowsUpTo returns the numbers 0 to n-1.
//
// Parameters:
//   - n: how many.
//
// Returns:
//   - []int: the numbers.
func rowsUpTo(n int) []int {
	out := make([]int, 0, n)
	for i := range n {
		out = append(out, i)
	}

	return out
}

// TestLines covers lines of a view's own type:
//   - a listing that shows nothing at all when it holds nothing.
//   - the lines after its last row, which stand in place of the empty note. They show where its end
//     shows and nowhere past it.
func TestLines(t *testing.T) {
	t.Parallel()

	var asked []int

	line := func(n *int) string { return strconv.Itoa(*n) }
	gaps := Gaps[string]{Loading: "loading", Failed: "failed", Pending: "…", Empty: nil, Last: nil}

	empty := newList(0, 3, &asked)
	landAll(t, empty, 1, empty.Load(t.Context(), 1))
	assert.Empty(t, Lines(empty, 0, 3, line, &gaps), "nothing shows for a listing that holds nothing")

	gaps.Last = []string{"new"}
	assert.Equal(t, []string{"new"}, Lines(empty, 0, 3, line, &gaps), "the last line stands in for the empty one")

	two := newList(2, 3, &asked)
	landAll(t, two, 1, two.Load(t.Context(), 1))
	assert.Equal(t, []string{"0", "1", "new"}, Lines(two, 0, 3, line, &gaps))
	assert.Equal(t, []string{"1"}, Lines(two, 1, 1, line, &gaps), "the last line shows only where the end shows")
}
