// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// Playlists table, from the 120x36 Playlists boards.
const (
	// Title is the Playlists view's name and its panel's title.
	Title = "Playlists"
	// NewPlaylistCopy is the row that creates one of gofi's own playlists, in the Playlists view
	// and in the Add to playlist menu.
	NewPlaylistCopy = "+ New playlist"
	// countCells is how many cells the playlist count keeps free in the title. It is the cells the
	// album count keeps, less the three Playlists is longer than Albums. So the toolbar keeps its
	// place, as the boards show.
	countCells = 3
	// videosWidth is the width of the track or video count column, which holds 1,287 under its
	// title.
	videosWidth = 6
	// videosTitle heads the count column of a YouTube source's playlists.
	videosTitle = "Videos"
	// tracksTitle heads the count column of any other source's playlists.
	tracksTitle = "Tracks"
	// lengthWidth is the width of a playlist's length in hours, minutes and seconds, such as
	// 98:41:12, with a cell to spare for a hundred hours.
	lengthWidth = 9
	// loadingCopy follows style.GlyphLoading while the first playlists load, before the name of
	// the source. No board shows it.
	loadingCopy = " loading playlists from "
	// noPlaylistsCopy is the one row of a listing that holds no playlists, such as gofi's before
	// the first playlist or YouTube's with no account.
	noPlaylistsCopy = "No playlists yet"
	// minutesPerHour is the minutes in an hour, which a playlist's length counts in.
	minutesPerHour = 60
)

// columnsOf lays out the columns of the playlists table across the inside of a panel. The
// playlist and its owner sit as the Albums table lays out the album and the artist. The track or
// video count and the length sit at the right edge, two cells apart. The length ends one cell
// before the border. The playlist takes half the width left of the length, up to
// [table.AlbumMaxWidth], and the owner follows it, up to [table.ArtistMaxWidth].
//
// Parameters:
//   - area: the inside of the panel.
//   - key: the key of the source whose playlists the table lists, whose kind names the count
//     column: Videos for YouTube, and Tracks for any other.
//
// Returns:
//   - []table.Column: the columns, in the order of a row's cells.
func columnsOf(area *layout.Rect, key string) []table.Column {
	right := area.Col + area.Width - 1
	lengthCol := right - lengthWidth
	videosCol := lengthCol - table.LengthGap - videosWidth

	nameCol := area.Col + layout.Margin
	nameWidth := max(min((lengthCol-nameCol)/layout.Halves, table.AlbumMaxWidth), 0)
	ownerCol := nameCol + nameWidth + layout.Margin
	ownerWidth := max(min(videosCol-layout.Margin-ownerCol, table.ArtistMaxWidth), 0)

	return []table.Column{
		{Title: "Playlist", Col: nameCol, Width: nameWidth, AlignRight: false},
		{Title: "Owner", Col: ownerCol, Width: ownerWidth, AlignRight: false},
		{Title: countTitle(key), Col: videosCol, Width: videosWidth, AlignRight: true},
		{Title: table.LengthTitle, Col: lengthCol, Width: lengthWidth, AlignRight: true},
	}
}

// playlistRow returns the table row of a loaded playlist, with its cells in the order of the
// playlists table's columns: the playlist, its owner, the track or video count and the length. An
// unknown count or length shows nothing.
//
// Parameters:
//   - playlist: the playlist's row.
//   - playing: the current item, or the zero item.
//
// Returns:
//   - table.Row: the row, marked when the current item plays from the playlist.
func playlistRow(playlist *catalog.Album, playing *queue.Item) table.Row {
	return table.Row{
		Cells: []string{
			playlist.Title, playlist.Artist, videosText(playlist.Tracks), format.Length(playlist.Duration),
		},
		Note:     nil,
		Playing:  playing.IsFrom(library.OriginOf(playlist)),
		Pending:  false,
		Favorite: false, Failed: false,
	}
}

// cardRow returns the row of a playlist's card in the grid: its title, its owner, and its count
// with its noun. The count reads as in 412 videos or 42 tracks, on the line an album's year takes.
//
// Parameters:
//   - playlist: the playlist's row.
//   - playing: the current item, or the zero item.
//
// Returns:
//   - table.Row: the row, marked when the current item plays from the playlist.
func cardRow(playlist *catalog.Album, playing *queue.Item) table.Row {
	return table.Row{
		Cells:    []string{playlist.Title, playlist.Artist, caption.PlaylistCount(playlist.Source, playlist.Tracks)},
		Note:     nil,
		Playing:  playing.IsFrom(library.OriginOf(playlist)),
		Pending:  false,
		Favorite: false, Failed: false,
	}
}

// countTitle returns the title of the count column of a source's playlists.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - string: Videos for YouTube, or Tracks.
func countTitle(key string) string {
	if accounts.PlaysVideos(key) {
		return videosTitle
	}

	return tracksTitle
}

// videosText formats how many tracks or videos a playlist holds, such as 1,287, as the count
// column shows it.
//
// Parameters:
//   - count: the number of tracks or videos, or 0 or less when unknown.
//
// Returns:
//   - string: the count, or "" when it is unknown.
func videosText(count int) string {
	if count <= 0 {
		return ""
	}

	return format.Thousands(count)
}

// LengthText formats a playlist's length in hours and minutes, as the playlist detail and the
// delete dialog show it. It reads such as 27 h 48 min, or 48 min under an hour and 3 h on the
// hour. A length under a minute counts as a minute.
//
// Parameters:
//   - length: the length, or 0 or less when unknown.
//
// Returns:
//   - string: the length, or "" when it is unknown.
func LengthText(length time.Duration) string {
	if length <= 0 {
		return ""
	}

	total := max(int(length.Round(time.Minute)/time.Minute), 1)
	hours, minutes := total/minutesPerHour, total%minutesPerHour

	switch {
	case hours == 0:
		return strconv.Itoa(minutes) + " min"
	case minutes == 0:
		return strconv.Itoa(hours) + " h"
	default:
		return strconv.Itoa(hours) + " h " + strconv.Itoa(minutes) + " min"
	}
}

// newPlaylistRow returns the row that ends the list of gofi's own playlists and creates one. The
// row shows in text-dim.
//
// Returns:
//   - table.Row: the row.
func newPlaylistRow() table.Row {
	return table.Row{
		Cells: []string{NewPlaylistCopy}, Note: nil, Playing: false, Pending: true, Favorite: false, Failed: false,
	}
}
