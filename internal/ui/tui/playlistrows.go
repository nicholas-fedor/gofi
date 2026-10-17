// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// Playlists table, from the 120x36 Playlists boards.
const (
	// playlistsTitle is the Playlists view's name and its panel's title.
	playlistsTitle = "Playlists"
	// playlistCountCells is how many cells the playlist count keeps free in the title: the cells
	// the album count keeps, less the three Playlists is longer than Albums, so the toolbar keeps
	// its place, as the boards show.
	playlistCountCells = 3
	// videosWidth is the width of the track or video count column, which holds 1,287 under its
	// title.
	videosWidth = 6
	// videosTitle heads the count column of a YouTube source's playlists.
	videosTitle = "Videos"
	// tracksTitle heads the count column of any other source's playlists.
	tracksTitle = "Tracks"

	// playlistLengthWidth is the width of a playlist's length in hours, minutes and seconds, such
	// as 98:41:12, with a cell to spare for a hundred hours.
	playlistLengthWidth = 9
	// videoNoun counts a playlist's videos, as in 412 videos.
	videoNoun = "video"
	// trackNoun counts a playlist's tracks, as in 18 tracks.
	trackNoun = "track"
	// loadingPlaylistsCopy follows style.GlyphLoading while the first playlists load, before the name
	// of the source. No board shows it.
	loadingPlaylistsCopy = " loading playlists from "
	// noPlaylistsCopy is the one row of a listing that holds no playlists, such as gofi's before
	// the first playlist or YouTube's with no account.
	noPlaylistsCopy = "No playlists yet"
	// minutesPerHour is the minutes in an hour, which a playlist's length counts in.
	minutesPerHour = 60
)

// playlistColumns lays out the columns of the playlists table across the inside of a panel: the
// playlist and its owner as the Albums table lays out the album and the artist, and the track or
// video count and the length at the right edge, two cells apart, the length ending one cell
// before the border. The playlist takes half the width left of the length, up to [table.AlbumMaxWidth],
// and the owner follows it, up to [table.ArtistMaxWidth].
//
// Parameters:
//   - area: the inside of the panel.
//   - key: the key of the source whose playlists the table lists, whose kind names the count
//     column: Videos for YouTube, and Tracks for any other.
//
// Returns:
//   - []table.Column: the columns, in the order of a row's cells.
func playlistColumns(area *layout.Rect, key string) []table.Column {
	right := area.Col + area.Width - 1
	lengthCol := right - playlistLengthWidth
	videosCol := lengthCol - table.LengthGap - videosWidth

	nameCol := area.Col + layout.Margin
	nameWidth := max(min((lengthCol-nameCol)/layout.Halves, table.AlbumMaxWidth), 0)
	ownerCol := nameCol + nameWidth + layout.Margin
	ownerWidth := max(min(videosCol-layout.Margin-ownerCol, table.ArtistMaxWidth), 0)

	return []table.Column{
		{Title: "Playlist", Col: nameCol, Width: nameWidth, AlignRight: false},
		{Title: "Owner", Col: ownerCol, Width: ownerWidth, AlignRight: false},
		{Title: countTitle(key), Col: videosCol, Width: videosWidth, AlignRight: true},
		{Title: table.LengthTitle, Col: lengthCol, Width: playlistLengthWidth, AlignRight: true},
	}
}

// playlistRow returns the table row of a loaded playlist, with its cells in the order
// playlistColumns lays the columns out. An unknown count or length shows nothing.
//
// Parameters:
//   - playlist: the playlist's row.
//   - playing: the current item, or the zero item.
//
// Returns:
//   - table.Row: the row, marked when the current item plays from the playlist.
func playlistRow(playlist *sources.Album, playing *playback.Item) table.Row {
	return table.Row{
		Cells: []string{
			playlist.Title, playlist.Artist, videosText(playlist.Tracks), format.Length(playlist.Duration),
		},
		Note:     nil,
		Playing:  playsFromPlaylist(playing, playlist),
		Pending:  false,
		Favorite: false,
	}
}

// playlistCardRow returns the row of a playlist's card in the grid: its title, its owner, and
// its count with its noun, as in 412 videos or 42 tracks, on the line an album's year takes.
//
// Parameters:
//   - playlist: the playlist's row.
//   - playing: the current item, or the zero item.
//
// Returns:
//   - table.Row: the row, marked when the current item plays from the playlist.
func playlistCardRow(playlist *sources.Album, playing *playback.Item) table.Row {
	return table.Row{
		Cells:    []string{playlist.Title, playlist.Artist, playlistCount(playlist.Source, playlist.Tracks)},
		Note:     nil,
		Playing:  playsFromPlaylist(playing, playlist),
		Pending:  false,
		Favorite: false,
	}
}

// cardBuilder returns how the grid builds a loaded card's row: a playlist's card on a shelf of
// playlists, and an album's row otherwise, without the added time, which no card shows, so the
// grid reads no clock.
//
// Parameters:
//   - sh: the shelf, which says whether it holds playlists.
//   - playing: the current item, or the zero item, which marks the playing card.
//
// Returns:
//   - rowBuilder: the row of a loaded card.
func cardBuilder(sh *shelf, playing *playback.Item) rowBuilder {
	if sh.playlists {
		return func(playlist *sources.Album) table.Row { return playlistCardRow(playlist, playing) }
	}

	return func(album *sources.Album) table.Row { return albumRow(album, playing, time.Time{}) }
}

// noRowsCopy returns the one row of an empty listing of a shelf.
//
// Parameters:
//   - sh: the shelf, which says whether it holds playlists.
//
// Returns:
//   - string: noPlaylistsCopy for playlists, or noAlbumsCopy.
func noRowsCopy(sh *shelf) string {
	if sh.playlists {
		return noPlaylistsCopy
	}

	return noAlbumsCopy
}

// loadingLead returns the copy of the row shown while the first page of a shelf loads, before
// the name of the source.
//
// Parameters:
//   - sh: the shelf, which says whether it holds playlists.
//
// Returns:
//   - string: loadingPlaylistsCopy for playlists, or loadingCopy.
func loadingLead(sh *shelf) string {
	if sh.playlists {
		return loadingPlaylistsCopy
	}

	return loadingCopy
}

// countTitle returns the title of the count column of a source's playlists.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - string: videosTitle for YouTube, or tracksTitle.
func countTitle(key string) string {
	if videoSource(key) {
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

// playlistCount describes how many tracks or videos a playlist holds, such as 1 video or 412
// videos for a YouTube playlist, or 42 tracks for any other.
//
// Parameters:
//   - key: the key of the playlist's source.
//   - count: the number of tracks or videos, or 0 or less when unknown.
//
// Returns:
//   - string: the count with its noun, or "" when the count is unknown.
func playlistCount(key string, count int) string {
	if count <= 0 {
		return ""
	}

	if videoSource(key) {
		return format.Plural(count, videoNoun)
	}

	return format.Plural(count, trackNoun)
}

// playlistLength formats a playlist's length in hours and minutes, as the playlist detail shows
// it, such as 27 h 48 min, or 48 min under an hour and 3 h on the hour. A length under a minute
// counts as a minute.
//
// Parameters:
//   - length: the length, or 0 or less when unknown.
//
// Returns:
//   - string: the length, or "" when it is unknown.
func playlistLength(length time.Duration) string {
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

// endRows returns the rows of a listing that has ended: the row that creates a playlist after the
// last of gofi's own, or the one row that says a listing holds nothing.
//
// Parameters:
//   - rows: the rows so far.
//   - sh: the shelf.
//   - last: whether the row after the listing's last shows.
//   - pal: the styles of the rows that hold no album.
//
// Returns:
//   - []table.Row: the rows.
func endRows(rows []table.Row, sh *shelf, last bool, pal *style.Palette) []table.Row {
	length, _ := sh.albums.Length()

	switch {
	case sh.creates && last:
		return append(rows, newPlaylistRow())
	case length == 0:
		return append(rows, table.EmptyRow(noRowsCopy(sh), pal))
	default:
		return rows
	}
}

// newPlaylistRow returns the row that ends the list of gofi's own playlists, which creates one,
// in text-dim.
//
// Returns:
//   - table.Row: the row.
func newPlaylistRow() table.Row {
	return table.Row{Cells: []string{newPlaylistCopy}, Note: nil, Playing: false, Pending: true, Favorite: false}
}
