// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package grid

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// titleRow returns a row of an album that holds its title alone, as a test's row builder.
//
// Parameters:
//   - album: the album.
//
// Returns:
//   - table.Row: the row.
func titleRow(album *catalog.Album) table.Row {
	return table.Row{
		Cells: []string{album.Title}, Note: nil, Playing: false, Pending: false, Favorite: false, Failed: false, Selected: false,
	}
}

// TestRows covers the rows of a listing of albums:
//   - the loading row while nothing has loaded.
//   - each loaded album as the builder makes it, with the row after the last one where the end
//     shows.
//   - the empty row of a listing that holds nothing.
func TestRows(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	last := table.Row{
		Cells: []string{"+ New playlist"}, Note: nil, Playing: false, Pending: true, Favorite: false, Failed: false, Selected: false,
	}
	ends := Ends{Last: &last, Loading: " loading albums from Local", Empty: "No albums yet"}
	albums := library.BoardAlbums()[:2]

	waiting := listOf(pagerOf(albums, len(albums)))
	rows := Rows(waiting, 0, 3, titleRow, &ends, pal)
	require.Len(t, rows, 1)
	assert.Equal(t, []style.Segment{
		{Style: pal.Style(theme.Accent, theme.Background, false), Text: style.GlyphLoading},
		{Style: pal.Style(theme.TextMuted, theme.Background, false), Text: ends.Loading + style.GlyphPending},
	}, rows[0].Note)

	loaded := listOf(pagerOf(albums, len(albums)))
	for _, msg := range run(loaded.Load(t.Context(), testGen)) {
		loaded.Land(&msg.PageMsg, testGen)
	}

	rows = Rows(loaded, 0, 5, titleRow, &ends, pal)
	require.Len(t, rows, 3)
	assert.Equal(t, []string{albums[0].Title}, rows[0].Cells)
	assert.Equal(t, last, rows[2], "the row after the last album follows it")

	empty := listOf(pagerOf(nil, 0))
	for _, msg := range run(empty.Load(t.Context(), testGen)) {
		empty.Land(&msg.PageMsg, testGen)
	}

	noLast := Ends{Last: nil, Loading: ends.Loading, Empty: ends.Empty}
	rows = Rows(empty, 0, 5, titleRow, &noLast, pal)
	require.Len(t, rows, 1)
	assert.Equal(t, table.EmptyRow(ends.Empty, pal), rows[0])
}
