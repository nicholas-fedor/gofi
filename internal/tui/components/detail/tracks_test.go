// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestTrackTable covers the track columns of a panel. It also covers the number column widening and
// moving a cell right for the numbers of an album of several discs, with the title after it.
func TestTrackTable(t *testing.T) {
	t.Parallel()

	area := layout.Rect{Col: 0, Row: 0, Width: 94, Height: 17}

	tbl := TrackTable(&area, []string{"1", "11"})
	assert.Equal(t, []table.Column{
		{Title: "#", Col: 1, Width: 3, AlignRight: true},
		{Title: "Title", Col: 6, Width: 79, AlignRight: false},
		{Title: table.LengthTitle, Col: 87, Width: table.LengthWidth, AlignRight: true},
	}, tbl.Columns)

	tbl = TrackTable(&area, []string{"1-01", "2-12"})
	assert.Equal(t, table.Column{Title: "#", Col: 2, Width: 4, AlignRight: true}, tbl.Columns[0])
	assert.Equal(t, 8, tbl.Columns[1].Col)
}

// TestTrackRow covers a track's number, title, and length, marked only while it plays.
func TestTrackRow(t *testing.T) {
	t.Parallel()

	track := library.DetailTracks()[5]

	row := TrackRow("6", &track, true)
	assert.Equal(t, []string{"6", "Dissolved Girl", "6:05"}, row.Cells)
	assert.True(t, row.Playing)
	assert.False(t, TrackRow("6", &track, false).Playing)
}

// TestTrackStyles covers the styles of a row away from the cursor. They show the playing title, a
// row that cannot play dim throughout, and a row the user picked in the accent throughout.
func TestTrackStyles(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)

	styles := trackStyles(&table.Row{Playing: true}, pal)
	assert.Equal(t, pal.Style(theme.Playing, theme.Background, true), styles.Secondary)
	assert.Equal(t, pal.Muted, styles.Other)

	styles = trackStyles(&table.Row{Pending: true}, pal)
	assert.Equal(t, table.Styles{
		Primary: pal.Dim, Secondary: pal.Dim, Other: pal.Dim, Tag: pal.Dim, Marker: pal.Dim,
		Favorite: pal.Style(theme.Accent, theme.Background, false), Failed: pal.Dim,
		Selected: pal.Style(theme.Accent, theme.Background, false),
	}, styles)
	assert.Equal(t, pal.CursorBold, cursorStyles(pal).Secondary)

	accent := pal.Style(theme.Accent, theme.Background, false)
	styles = trackStyles(&table.Row{Selected: true}, pal)
	assert.Equal(t, []canvas.Style{accent, accent, accent, accent}, []canvas.Style{
		styles.Primary, styles.Secondary, styles.Other, styles.Selected,
	}, "a picked row takes the accent throughout")
	assert.Equal(t, pal.Style(theme.Accent, theme.Background, true),
		trackStyles(&table.Row{Selected: true, Playing: true}, pal).Secondary, "its title bold while it plays")
}
