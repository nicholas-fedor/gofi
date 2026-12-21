// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package grid

import (
	"github.com/nicholas-fedor/gofi/internal/tui/components/list"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Ends are the rows a listing shows where it has no loaded row. One shows while its first page
// loads, and one shows in an empty listing. The last follows the listing's last row, such as the
// row that creates a playlist.
type Ends struct {
	// Last is the row after the listing's last row, or nil for none.
	Last *table.Row
	// Loading is the text such as " loading albums from Local" that follows style.GlyphLoading
	// while the first page loads, before style.GlyphPending.
	Loading string
	// Empty is the one row of a listing that holds nothing.
	Empty string
}

// Rows returns the visible rows of a listing, such as of albums or of playlists.
//
// A loaded row shows as build gives it, and one still loading shows a dim ellipsis. While nothing
// has loaded, one row says the source is loading.
//
// A listing that has loaded ends with the row after its last, when ends gives one. After a failure,
// the first row that did not load says so, and the rows after it are blank. Rows past the end of
// the listing are blank too.
//
// Parameters:
//   - rows: the listing.
//   - first: the first visible row.
//   - visible: how many rows fit.
//   - build: the row of a loaded row of the listing, which marks the playing one.
//   - ends: the rows that show where the listing has no loaded row.
//   - pal: the styles of those rows.
//
// Returns:
//   - []table.Row: the rows, from the first visible one down.
func Rows[T any](
	rows *list.List[T], first, visible int, build func(row *T) table.Row, ends *Ends, pal *style.Palette,
) []table.Row {
	var last []table.Row

	if ends.Last != nil {
		last = []table.Row{*ends.Last}
	}

	return rows.Rows(first, visible, build, &list.Ends{
		Loading: loadingRow(ends.Loading, pal), Empty: table.EmptyRow(ends.Empty, pal), Failed: table.FailedRow(pal),
		Last: last,
	})
}

// loadingRow returns the row shown while the first page of albums or playlists loads.
//
// Parameters:
//   - text: the copy after the loading glyph, with the name of the source.
//   - pal: the styles to draw with.
//
// Returns:
//   - table.Row: the row.
func loadingRow(text string, pal *style.Palette) table.Row {
	return table.Row{Cells: nil, Tag: "", Note: []style.Segment{
		{Style: pal.Style(theme.Accent, theme.Background, false), Text: style.GlyphLoading},
		{Style: pal.Style(theme.TextMuted, theme.Background, false), Text: text + style.GlyphPending},
	}, Playing: false, Pending: false, Favorite: false, Failed: false, Selected: false}
}
