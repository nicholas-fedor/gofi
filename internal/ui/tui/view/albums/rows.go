// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/list"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// RowBuilder returns the table row of a loaded row of a listing: an album, or a playlist the
// Playlists view lists as one.
type RowBuilder func(album *media.Album) table.Row

// Ends are the rows a listing shows where it holds no loaded row: the row while its first page
// loads, the row of a listing that holds nothing, and the row after its last row, such as the row
// that creates a playlist.
type Ends struct {
	// Last is the row after the listing's last row, or nil for none.
	Last *table.Row
	// Loading follows style.GlyphLoading while the first page loads, such as " loading albums from
	// Local", before style.GlyphPending.
	Loading string
	// Empty is the one row of a listing that holds nothing.
	Empty string
}

// Rows of the Albums list that hold no album, from the design boards.
const (
	// loadingCopy follows style.GlyphLoading, before the name of the source.
	loadingCopy = " loading albums from "
	// emptyCopy is the one row of a listing that holds no albums. No board shows it.
	emptyCopy = "No albums yet"
)

// Rows returns the visible rows of a listing of albums, or of playlists listed as albums.
//
// A loaded row shows as build gives it. A row still loading shows a dim ellipsis. While nothing
// has loaded, one row says the source is loading. A listing that has loaded ends with the row
// after its last, when ends gives one. After a failure, the first row that did not load says so,
// and the rows after it stay blank. Rows past the end of the listing stay blank.
//
// Parameters:
//   - rows: the listing.
//   - first: the first visible row.
//   - visible: how many rows fit.
//   - build: the row of a loaded album, which marks the playing one.
//   - ends: the rows that hold no album.
//   - pal: the styles of the rows that hold no album.
//
// Returns:
//   - []table.Row: the rows, from the first visible one down.
func Rows(
	rows *list.List[media.Album], first, visible int, build RowBuilder, ends *Ends, pal *style.Palette,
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

// albumRow returns the table row of a loaded album, with its cells in the order columnsOf lays
// the columns out.
//
// Parameters:
//   - album: the album.
//   - playing: the current item, or the zero item.
//   - now: the time the added time counts from, or the zero time where it does not show.
//
// Returns:
//   - table.Row: the row, marked when the current item plays from the album.
func albumRow(album *media.Album, playing *playback.Item, now time.Time) table.Row {
	return table.Row{
		Cells: []string{
			album.Title, album.Artist, format.Year(album.Year), format.AlbumLength(album.Duration),
			tracksText(album.Tracks), album.Genre, format.AddedAgo(album.Added, now),
		},
		Note:     nil,
		Playing:  isPlaying(playing, album),
		Pending:  false,
		Favorite: false,
	}
}

// isPlaying reports whether the current item comes from album. An album held by two sources is
// marked only in the list of the source the item plays from.
//
// Parameters:
//   - item: the current item, or the zero item.
//   - album: the album of a table row.
//
// Returns:
//   - bool: whether the item plays from album's source and belongs to it.
func isPlaying(item *playback.Item, album *media.Album) bool {
	return item.Source == album.Source && item.Album == album.Title && item.Artist == album.Artist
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
	return table.Row{Cells: nil, Note: []style.Segment{
		{Style: pal.Style(theme.Accent, theme.Background, false), Text: style.GlyphLoading},
		{Style: pal.Style(theme.TextMuted, theme.Background, false), Text: text + style.GlyphPending},
	}, Playing: false, Pending: false, Favorite: false}
}

// tracksText formats an album's track count, or nothing when it is unknown.
//
// Parameters:
//   - tracks: the track count, or 0.
//
// Returns:
//   - string: the count, or "".
func tracksText(tracks int) string {
	if tracks <= 0 {
		return ""
	}

	return strconv.Itoa(tracks)
}
