// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albumdetail

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// TestTrackTable covers the track columns of a panel, and the number column widening and moving a
// cell right for the numbers of an album of several discs, with the title after it.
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

// TestTrackRow covers a track's number, title and length, marked only while the current item
// plays it from its own source.
func TestTrackRow(t *testing.T) {
	t.Parallel()

	track := designtest.DetailTracks()[5]
	playing := playback.ItemOf(track)

	row := TrackRow("6", &track, &playing)
	assert.Equal(t, []string{"6", "Dissolved Girl", "6:05"}, row.Cells)
	assert.True(t, row.Playing)

	playing.Source = "navidrome:3"
	assert.False(t, TrackRow("6", &track, &playing).Playing, "another source's track is not marked")
	assert.False(t, TrackRow("6", &track, &playback.Item{}).Playing)
	assert.False(t, plays(&playback.Item{Source: sources.LocalKey}, &track), "an item with no Ref plays no track")
}

// TestTrackStyles covers the styles of a row away from the cursor: the playing title, and a row
// that cannot play dim throughout.
func TestTrackStyles(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)

	styles := TrackStyles(&table.Row{Playing: true}, pal)
	assert.Equal(t, pal.Style(theme.Playing, theme.Background, true), styles.Secondary)
	assert.Equal(t, pal.Muted, styles.Other)

	styles = TrackStyles(&table.Row{Pending: true}, pal)
	assert.Equal(t, table.Styles{
		Primary: pal.Dim, Secondary: pal.Dim, Other: pal.Dim, Marker: pal.Dim,
		Favorite: pal.Style(theme.Accent, theme.Background, false),
	}, styles)
	assert.Equal(t, pal.CursorBold, cursorStyles(pal).Secondary)
}
