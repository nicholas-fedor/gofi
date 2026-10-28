// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/library/availability"

	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/caption"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/albumdetail"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/nowplaying"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// Playlist detail, from the 120x36 playlist detail board.
const (
	// channelWidth is the most cells the Channel or Artist column of a playlist's tracks takes,
	// before the length. A narrower panel gives it half the room between the title and the length.
	channelWidth = 34
	// sourceWidth is the width of the Source column, which holds source removed.
	sourceWidth = 14
	// artistTitle heads the column of a playlist's tracks' artists.
	artistTitle = "Artist"
	// channelTitle heads the column of a YouTube playlist's videos' channels.
	channelTitle = "Channel"
	// loadingVideosCopy follows style.GlyphLoading while a YouTube playlist's videos load. No
	// board shows it.
	loadingVideosCopy = " loading videos"
)

// drawDetail draws the playlist detail panel as the album detail draws an album: the playlist's
// thumbnail, its owner and its videos or tracks in the album's places, and the range of the
// tracks that show in the bottom border. The rows of gofi's own lists name their sources, and
// Favorites and Recently played show each row's kind and say when they hold nothing.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - detail: the detail's state.
//   - st: the playback state, whose current item marks the track that plays from the playlist.
//   - look: which tracks are favorites, and the playlist's thumbnail.
//   - pal: the styles to draw with.
func drawDetail(
	cv *canvas.Canvas, area *layout.Rect, detail *detail, st *playback.State, look *Look, pal *style.Palette,
) {
	numbers := detail.numbers()
	playing, _ := st.CurrentItem()
	empty := ""

	if detail.builtin() != "" {
		empty = builtinEmptyCopy(detail)
	}

	page := albumdetail.Page{
		Cover:   look.DetailCover,
		List:    &detail.list,
		Columns: func(part *layout.Rect) table.Table { return trackTable(part, numbers, detail) },
		Row: func(at int) table.Row {
			row := detailRow(detail, at, numbers[at], &playing)

			row.Favorite = detail.marked(at, look.Favorites)

			return row
		},
		Title:    detail.album.Title,
		Footer:   footer(detail, albumdetail.TrackRows(area.Height)),
		Artist:   detail.album.Artist,
		Meta:     meta(detail),
		Encoding: caption.Encoding(albumdetail.SharedFormat(detail.list.Tracks)),
		Hint:     detailHint(detail),
		Loading:  loadingText(detail),
		Empty:    empty,
		Favorite: false,
	}

	albumdetail.DrawPage(cv, area, &page, pal)
}

// meta returns the meta row of a playlist's detail: its track or video count and its length in
// hours and minutes, or what Favorites or Recently played holds.
//
// Parameters:
//   - detail: the detail's state.
//
// Returns:
//   - string: the known parts, joined by [albumdetail.MetaSeparator].
func meta(detail *detail) string {
	if detail.builtin() != "" {
		return builtinMeta(detail)
	}

	count, length := albumdetail.Totals(&detail.album, &detail.list)
	parts := []string{caption.PlaylistCount(detail.album.Source, count), LengthText(length)}

	return strings.Join(
		slices.DeleteFunc(parts, func(part string) bool { return part == "" }), albumdetail.MetaSeparator,
	)
}

// trackTable lays out the columns of a playlist's detail: the number, the title and the length as
// the album detail lays them out, and the track's artist between the title and the length,
// channelWidth cells wide, or half the room between them in a narrower panel. The artist's column
// reads Channel for a YouTube playlist, whose videos name their channels, and Artist for any
// other. One of gofi's own playlists, Favorites and Recently played add a Source column between
// the artist and the length, which names each row's source, taking its room from the artist.
// Favorites and Recently played head the # column with nothing, since it shows each row's icon,
// and Recently played says when each play started in place of the length.
//
// Parameters:
//   - area: the part of the panel the table takes.
//   - numbers: the numbers the tracks show, in playlist order.
//   - detail: the detail's state, whose playlist's source names the columns.
//
// Returns:
//   - table.Table: the columns, in the order of a row's cells, and the marker column, with no
//     rows.
func trackTable(area *layout.Rect, numbers []string, detail *detail) table.Table {
	tbl := albumdetail.TrackTable(area, numbers)
	number, title, length := tbl.Columns[0], tbl.Columns[1], tbl.Columns[2]

	switch detail.builtin() {
	case library.RecentRef:
		number.Title = ""
		length = table.Column{
			Title: playedTitle, Col: area.Col + area.Width - 1 - playedWidth, Width: playedWidth, AlignRight: true,
		}
	case library.FavoritesRef:
		number.Title = ""
	default:
		// The other playlists number their tracks and give their lengths.
	}

	artistName := artistTitle
	if accounts.PlaysVideos(detail.album.Source) {
		artistName = channelTitle
	}

	width := max(min(channelWidth, title.Width/layout.Halves), 0)
	end := length.Col

	var origin []table.Column

	if detail.sourced() {
		source := table.Column{
			Title: nowplaying.SourceLabel, Col: end - layout.Margin - sourceWidth, Width: sourceWidth,
			AlignRight: false,
		}

		origin, end = []table.Column{source}, source.Col
		width = max(min(width, (end-title.Col)/layout.Halves), 0)
	}

	artist := table.Column{Title: artistName, Col: end - layout.Margin - width, Width: width, AlignRight: false}

	title.Width = max(artist.Col-layout.Margin-title.Col, 0)
	tbl.Columns = append(append([]table.Column{number, title, artist}, origin...), length)

	return tbl
}

// detailRow returns the table row of a track of a playlist's detail, which shows its artist, or
// its channel, before its length. A gofi playlist's entry shows the name of its source before its
// length, and one that cannot play is dimmed, its source naming why. Another playlist's track
// that does not play in full is dimmed, with why in place of its channel or artist: unavailable
// for one its source found cannot play or blocks, and preview only for a SoundCloud track served
// as a preview alone. A playlist's track shows the playing marker only while the current item was
// queued from the playlist. Favorites and Recently played show their rows as builtinRow gives
// them.
//
// Parameters:
//   - detail: the detail's state.
//   - at: the track's place in the detail.
//   - number: the number the track shows, such as 6 or 2-6.
//   - playing: the current item, or the zero item.
//
// Returns:
//   - table.Row: the row, marked when the item plays the track.
func detailRow(detail *detail, at int, number string, playing *playback.Item) table.Row {
	if detail.builtin() != "" {
		return builtinRow(detail, at, number, playing)
	}

	track := &detail.list.Tracks[at]
	row := albumdetail.TrackRow(number, track, playing)

	if !playing.IsFrom(originOf(&detail.album)) {
		row.Playing = false
	}

	switch {
	case detail.entries != nil:
		row.Cells = []string{number, track.Title, track.Artist, detailOrigin(detail, at), format.Length(track.Duration)}
		row.Pending = detail.entries[at].Availability != availability.Available
	case isGone(detail.gone, track):
		why := availabilityOf(detail.gone, track).String()

		row.Cells = []string{number, track.Title, why, format.Length(track.Duration)}
		row.Pending = true
	default:
		row.Cells = []string{number, track.Title, track.Artist, format.Length(track.Duration)}
	}

	return row
}

// detailOrigin returns the name of the source of a row of gofi's own lists, or why it cannot
// play.
//
// Parameters:
//   - detail: the detail's state.
//   - at: the row's place.
//
// Returns:
//   - string: the name, or "" while the names are not known.
func detailOrigin(detail *detail, at int) string {
	if at >= len(detail.origins) {
		return ""
	}

	return detail.origins[at]
}

// footer describes the tracks of a playlist's detail that show, such as 1–15 of 412, for its
// bottom border.
//
// Parameters:
//   - detail: the detail's state.
//   - visible: how many tracks fit in the panel.
//
// Returns:
//   - string: the range, or "" while no track has loaded.
func footer(detail *detail, visible int) string {
	count := len(detail.list.Tracks)
	offset := paging.Scrolled(detail.list.Pos.Offset, detail.list.Pos.Cursor, visible, count)

	return paging.RangeText(offset, visible, count, format.Thousands(count))
}

// loadingText returns the copy after the loading glyph while the detail's tracks load.
//
// Parameters:
//   - detail: the detail's state.
//
// Returns:
//   - string: loadingVideosCopy for a YouTube playlist, or [table.LoadingTracks].
func loadingText(detail *detail) string {
	if accounts.PlaysVideos(detail.album.Source) {
		return loadingVideosCopy
	}

	return table.LoadingTracks
}
