// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Draw draws the album detail panel:
//   - the album's cover.
//   - its title, marked when it is a favorite.
//   - its artist and its meta row.
//   - the buttons.
//   - its tracks with their numbers and lengths, each marked when it is a favorite.
//
// The track count and the album length sit in the bottom border. It changes nothing in state:
// drawing only makes sure the cursor row shows.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - frame: the playback state, whose current item marks the track that plays when it comes
//     from the album's source, which rows are favorites, and the covers.
//   - pal: the styles to draw with.
func (d *Detail) Draw(cv *canvas.Canvas, area *layout.Rect, frame *view.Frame, pal *style.Palette) {
	album, list := &d.album, &d.list
	numbers := caption.TrackNumbers(list.Tracks)
	playing, _ := frame.Playback.CurrentItem()

	var link any

	if album.ArtistRef != "" {
		artist := catalog.Artist{Source: album.Source, Ref: album.ArtistRef, Name: album.Artist, Albums: 0}

		link = artistZone{artist: artist}
	}

	page := detail.Page{
		Cover:   frame.Covers.Cover(album.Source, album.Ref, detail.Tile(), pal.Theme.Color(theme.Background)),
		List:    list,
		Columns: func(part *layout.Rect) table.Table { return detail.TrackTable(part, numbers) },
		Row: func(at int) table.Row {
			row := detail.TrackRow(numbers[at], &list.Tracks[at], playing.IsTrack(&list.Tracks[at]))

			row.Favorite = frame.Marks.Track(&list.Tracks[at])

			return row
		},
		Title:      album.Title,
		Footer:     detailFooter(album, list),
		Picked:     caption.Selected(list.Selection.Len()),
		Artist:     album.Artist,
		ArtistLink: link,
		Meta:       detailMeta(album, list),
		Encoding:   caption.Encoding(detail.SharedFormat(list.Tracks)),
		Hint:       detail.BackHint,
		Loading:    table.LoadingTracks,
		Empty:      "",
		Favorite:   frame.Marks.Album(album),
	}

	detail.DrawPage(cv, area, &page, pal)
}

// detailFooter returns the bottom border text of the album detail: the track count and the album
// length, such as "11 tracks · 63:23".
//
// Parameters:
//   - album: the album.
//   - list: its tracks.
//
// Returns:
//   - string: the known parts, or "" when neither is known.
func detailFooter(album *catalog.Album, list *detail.List) string {
	count, length := detail.Totals(album, list)

	total := ""
	if length > 0 {
		total = format.AlbumLength(length)
	}

	return format.Join(trackCount(count), total)
}

// detailMeta returns the meta row of the album detail: the year, the genre, the track count and the
// length in minutes, each left out when unknown.
//
// Parameters:
//   - album: the album.
//   - list: its tracks.
//
// Returns:
//   - string: the known parts, joined by MetaSeparator.
func detailMeta(album *catalog.Album, list *detail.List) string {
	count, length := detail.Totals(album, list)
	parts := []string{format.Year(album.Year), album.Genre, trackCount(count), minutes(length)}

	return strings.Join(slices.DeleteFunc(parts, func(part string) bool { return part == "" }), detail.MetaSeparator)
}

// minutes formats an album's length in whole minutes, such as "63 min". A length under a minute
// counts as one.
//
// Parameters:
//   - length: the length, or 0 when unknown.
//
// Returns:
//   - string: the minutes, or "" when the length is unknown.
func minutes(length time.Duration) string {
	if length <= 0 {
		return ""
	}

	return strconv.Itoa(max(int(length.Round(time.Minute)/time.Minute), 1)) + " min"
}

// trackCount formats a track count, such as "1 track" or "11 tracks".
//
// Parameters:
//   - count: the number of tracks, or -1 when unknown.
//
// Returns:
//   - string: the count with its noun, or "" when the count is unknown.
func trackCount(count int) string {
	if count < 0 {
		return ""
	}

	return format.Plural(count, "track")
}
