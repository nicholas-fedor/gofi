// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// describe writes lines compactly: H and the group for a header, L and the kind's letter for a
// label, the kind's letter and the index for a row, and - for a blank line. The letters are a
// for artists, b for albums and t for tracks.
func describe(lines []searchLine) string {
	letters := map[resultKind]string{kindArtist: "a", kindAlbum: "b", kindTrack: "t"}
	parts := make([]string, 0, len(lines))

	for _, line := range lines {
		switch line.what {
		case lineHeader:
			parts = append(parts, fmt.Sprintf("H%d", line.group))
		case lineLabel:
			parts = append(parts, "L"+letters[line.kind])
		case lineItem:
			parts = append(parts, fmt.Sprintf("%s%d", letters[line.kind], line.index))
		default:
			parts = append(parts, "-")
		}
	}

	return strings.Join(parts, " ")
}

// rowsOf writes count rows of one kind, as describe does.
func rowsOf(letter string, count int) string {
	parts := make([]string, 0, count)
	for i := range count {
		parts = append(parts, fmt.Sprintf("%s%d", letter, i))
	}

	return strings.Join(parts, " ")
}

// TestSearchLines covers the layout of the results: every source searched shows up to 3
// artists, 5 albums and 10 tracks with blank lines between kinds while they fit, drops those
// blank lines first, then shares the rows out among the kinds as the 80x24 board does, and
// keeps every header while it can. One source searched shows up to 50 of each kind, unclipped,
// for the view to scroll.
func TestSearchLines(t *testing.T) {
	t.Parallel()

	spaced := "H0 La a0 - Lb " + rowsOf("b", 5) + " - Lt " + rowsOf("t", 10) + " - H1 H2 H3"

	// tests lists each panel height and the lines it gives.
	tests := []struct {
		// name names the case.
		name string
		// state builds the search.
		state func(t *testing.T, rows int) *searchState
		// want describes the lines.
		want string
		// rows is the inside height of the panel.
		rows int
	}{
		{name: "no limit", state: boardState, rows: 0, want: spaced},
		{name: "fits with blank lines", state: boardState, rows: 26, want: spaced},
		{
			name: "drops the blank lines between kinds", state: boardState, rows: 25,
			want: "H0 La a0 Lb " + rowsOf("b", 5) + " Lt " + rowsOf("t", 10) + " - H1 H2 H3",
		},
		{
			name: "80x24 board", state: boardState, rows: 15,
			want: "H0 La a0 Lb b0 b1 b2 Lt t0 t1 t2 - H1 H2 H3",
		},
		{name: "room for one kind", state: boardState, rows: 8, want: "H0 La a0 - H1 H2 H3"},
		{name: "headers only", state: boardState, rows: 5, want: "H0 H1 H2 H3"},
		{name: "not even every header", state: boardState, rows: 3, want: "H0 H1 H2"},
		{
			name: "one source scrolls", state: singleState, rows: 15,
			want: "H0 La a0 - Lb b0 b1 b2 - Lt " + rowsOf("t", 12),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := tt.state(t, tt.rows)

			assert.Equal(t, tt.want, describe(s.lines(tt.rows)))
		})
	}
}

// TestShareOut covers sharing rows out one kind at a time in display order, a kind's first row
// paying for its label, and kinds that want nothing more stepping aside for the rest.
func TestShareOut(t *testing.T) {
	t.Parallel()

	// tests lists each budget and the rows it gives.
	tests := []struct {
		// name names the case.
		name string
		// want is what each group would show.
		want []shares
		// got is what each group should show.
		got []shares
		// budget is the lines to share.
		budget int
	}{
		{name: "nothing to share", want: []shares{{3, 5, 10}}, got: []shares{{}}, budget: 0},
		{name: "board", want: []shares{{1, 5, 10}, {}, {}, {}}, got: []shares{{1, 3, 3}, {}, {}, {}}, budget: 10},
		{name: "everything fits", want: []shares{{1, 2, 0}}, got: []shares{{1, 2, 0}}, budget: 20},
		{name: "no label without its row", want: []shares{{1, 5, 10}}, got: []shares{{1, 2, 0}}, budget: 5},
		{
			name: "groups in display order", want: []shares{{0, 0, 10}, {0, 0, 10}},
			got: []shares{{0, 0, 4}, {0, 0, 4}}, budget: 10,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.got, shareOut(tt.want, tt.budget))
		})
	}
}
