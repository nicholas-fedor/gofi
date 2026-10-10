// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// Playlists table, from the 120x36 YouTube playlists board.
const (
	// playlistsTitle is the Albums panel's title while it lists playlists.
	playlistsTitle = "Playlists"
	// playlistCountCells is how many cells the playlist count keeps free in the title: the cells
	// the album count keeps, less the three Playlists is longer than Albums, so the toolbar keeps
	// its place, as the board shows.
	playlistCountCells = 3
	// videosWidth is the width of the video count column, which holds 1,287 under its title.
	videosWidth = 6
	// playlistLengthWidth is the width of a playlist's length in hours, minutes and seconds, such
	// as 98:41:12, with a cell to spare for a hundred hours.
	playlistLengthWidth = 9
	// videoNoun counts a playlist's videos, as in 412 videos.
	videoNoun = "video"
	// loadingPlaylistsCopy follows glyphLoading while the first playlists load, before the name
	// of the source. No board shows it.
	loadingPlaylistsCopy = " loading playlists from "
	// noPlaylistsCopy is the one row of a listing that holds no playlists, such as YouTube's with
	// no account. No board shows it.
	noPlaylistsCopy = "No playlists yet"
	// minutesPerHour is the minutes in an hour, which a playlist's length counts in.
	minutesPerHour = 60
)

// playlistColumns lays out the columns of the playlists table across the inside of a panel: the
// playlist and its owner as the Albums table lays out the album and the artist, and the video
// count and the length at the right edge, two cells apart, the length ending one cell before the
// border. The playlist takes half the width left of the length, up to albumMaxWidth, and the
// owner follows it, up to artistMaxWidth.
//
// Parameters:
//   - area: the inside of the panel.
//
// Returns:
//   - []column: the columns, in the order of a row's cells.
func playlistColumns(area *rect) []column {
	right := area.col + area.width - 1
	lengthCol := right - playlistLengthWidth
	videosCol := lengthCol - lengthGap - videosWidth

	nameCol := area.col + margin
	nameWidth := max(min((lengthCol-nameCol)/halves, albumMaxWidth), 0)
	ownerCol := nameCol + nameWidth + margin
	ownerWidth := max(min(videosCol-margin-ownerCol, artistMaxWidth), 0)

	return []column{
		{title: "Playlist", col: nameCol, width: nameWidth, alignRight: false},
		{title: "Owner", col: ownerCol, width: ownerWidth, alignRight: false},
		{title: "Videos", col: videosCol, width: videosWidth, alignRight: true},
		{title: lengthTitle, col: lengthCol, width: playlistLengthWidth, alignRight: true},
	}
}

// playlistRow returns the table row of a loaded playlist, with its cells in the order
// playlistColumns lays the columns out. An unknown video count or length shows nothing.
//
// Parameters:
//   - playlist: the playlist's row.
//   - playing: the current item, or the zero item.
//
// Returns:
//   - tableRow: the row, marked when the current item plays from the playlist.
func playlistRow(playlist *sources.Album, playing *playback.Item) tableRow {
	return tableRow{
		cells:   []string{playlist.Title, playlist.Artist, videosText(playlist.Tracks), trackLength(playlist.Duration)},
		note:    nil,
		playing: playsFromPlaylist(playing, playlist),
		pending: false,
	}
}

// playlistCardRow returns the row of a playlist's card in the grid: its title, its owner, and
// its video count with its noun, as in 412 videos, on the line an album's year takes.
//
// Parameters:
//   - playlist: the playlist's row.
//   - playing: the current item, or the zero item.
//
// Returns:
//   - tableRow: the row, marked when the current item plays from the playlist.
func playlistCardRow(playlist *sources.Album, playing *playback.Item) tableRow {
	return tableRow{
		cells:   []string{playlist.Title, playlist.Artist, videoCount(playlist.Tracks)},
		note:    nil,
		playing: playsFromPlaylist(playing, playlist),
		pending: false,
	}
}

// cardBuilder returns how the grid builds a loaded card's row: a playlist's card while the tab
// lists playlists, and an album's row otherwise, without the added time, which no card shows,
// so the grid reads no clock.
//
// Parameters:
//   - vw: the TUI state, which says whether playlists show.
//   - playing: the current item, or the zero item, which marks the playing card.
//
// Returns:
//   - rowBuilder: the row of a loaded card.
func cardBuilder(vw *view, playing *playback.Item) rowBuilder {
	if vw.playlists {
		return func(playlist *sources.Album) tableRow { return playlistCardRow(playlist, playing) }
	}

	return func(album *sources.Album) tableRow { return albumRow(album, playing, time.Time{}) }
}

// noRowsCopy returns the one row of an empty listing of the Albums tab.
//
// Parameters:
//   - vw: the TUI state, which says whether playlists show.
//
// Returns:
//   - string: noPlaylistsCopy while playlists show, or noAlbumsCopy.
func noRowsCopy(vw *view) string {
	if vw.playlists {
		return noPlaylistsCopy
	}

	return noAlbumsCopy
}

// loadingLead returns the copy of the row shown while the first page of the Albums tab loads,
// before the name of the source.
//
// Parameters:
//   - vw: the TUI state, which says whether playlists show.
//
// Returns:
//   - string: loadingPlaylistsCopy while playlists show, or loadingCopy.
func loadingLead(vw *view) string {
	if vw.playlists {
		return loadingPlaylistsCopy
	}

	return loadingCopy
}

// videosText formats how many videos a playlist holds, such as 1,287, as the Videos column shows
// it.
//
// Parameters:
//   - count: the number of videos, or 0 or less when unknown.
//
// Returns:
//   - string: the count, or "" when it is unknown.
func videosText(count int) string {
	if count <= 0 {
		return ""
	}

	return thousands(count)
}

// videoCount describes how many videos a playlist holds, such as 1 video or 412 videos.
//
// Parameters:
//   - count: the number of videos, or 0 or less when unknown.
//
// Returns:
//   - string: the count with its noun, or "" when the count is unknown.
func videoCount(count int) string {
	if count <= 0 {
		return ""
	}

	return plural(count, videoNoun)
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
