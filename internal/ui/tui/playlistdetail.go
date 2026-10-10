// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// Playlist detail, from the 120x36 YouTube playlist board.
const (
	// detailChannelWidth is the most cells the Channel column of a playlist's videos takes, before
	// the length. A narrower panel gives it half the room between the title and the length.
	detailChannelWidth = 34
	// loadingVideosCopy follows glyphLoading while a playlist's videos load. No board shows it.
	loadingVideosCopy = " loading videos"
)

// detailTable lays out the track columns of the album detail, or the video columns of a
// playlist's detail.
//
// Parameters:
//   - area: the part of the panel the table takes.
//   - detail: the view's state, which says whether it shows a playlist.
//   - numbers: the numbers the tracks show, in order.
//
// Returns:
//   - table: the columns and the marker column, with no rows.
func detailTable(area *rect, detail *albumDetailState, numbers []string) table {
	if detail.playlist {
		return playlistTrackTable(area, numbers)
	}

	return detailTrackTable(area, numbers)
}

// playlistTrackTable lays out the video columns of a playlist's detail: the number, the title and
// the length as the album detail lays them out, and the channel between the title and the length,
// detailChannelWidth cells wide, or half the room between them in a narrower panel.
//
// Parameters:
//   - area: the part of the panel the table takes.
//   - numbers: the numbers the videos show, in playlist order.
//
// Returns:
//   - table: the columns, in the order of a row's cells, and the marker column, with no rows.
func playlistTrackTable(area *rect, numbers []string) table {
	tbl := detailTrackTable(area, numbers)
	number, title, length := tbl.columns[0], tbl.columns[1], tbl.columns[2]

	width := max(min(detailChannelWidth, title.width/halves), 0)
	channel := column{title: "Channel", col: length.col - margin - width, width: width, alignRight: false}

	title.width = max(channel.col-margin-title.col, 0)
	tbl.columns = []column{number, title, channel, length}

	return tbl
}

// detailRow returns the table row of a track of the album detail, or of a video of a playlist's
// detail, which shows its channel before its length.
//
// Parameters:
//   - detail: the view's state, which says whether it shows a playlist.
//   - number: the number the track shows, such as 6 or 2-6.
//   - track: the track.
//   - playing: the current item, or the zero item.
//
// Returns:
//   - tableRow: the row, marked when the item plays the track.
func detailRow(detail *albumDetailState, number string, track *sources.Track, playing *playback.Item) tableRow {
	row := detailTrackRow(number, track, playing)
	if detail.playlist {
		row.cells = []string{number, track.Title, track.Artist, trackLength(track.Duration)}
	}

	return row
}

// detailLoadingCopy returns the copy after the loading glyph while the detail's tracks load.
//
// Parameters:
//   - detail: the view's state, which says whether it shows a playlist.
//
// Returns:
//   - string: loadingVideosCopy for a playlist, or loadingTracksCopy.
func detailLoadingCopy(detail *albumDetailState) string {
	if detail.playlist {
		return loadingVideosCopy
	}

	return loadingTracksCopy
}

// playlistFooter describes the videos of a playlist's detail that show, such as 1–15 of 412,
// for its bottom border.
//
// Parameters:
//   - detail: the view's state.
//   - visible: how many videos fit in the panel.
//
// Returns:
//   - string: the range, or "" while no video has loaded.
func playlistFooter(detail *albumDetailState, visible int) string {
	count := len(detail.tracks)
	offset := scrolled(detail.pos.offset, detail.pos.cursor, visible, count)

	return rangeText(offset, visible, count, thousands(count))
}
