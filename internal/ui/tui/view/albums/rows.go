// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// Rows of the Albums list that hold no album, from the design boards.
const (
	// loadingCopy follows style.GlyphLoading, before the name of the source.
	loadingCopy = " loading albums from "
	// emptyCopy is the one row of a listing that holds no albums. No board shows it.
	emptyCopy = "No albums yet"
)

// albumRow returns the table row of a loaded album, with its cells in the order of the Albums
// table's columns: the album, the artist, the year, the length, the track count, the genre and the
// added time.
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
		Playing:  playing.IsOfAlbum(album),
		Pending:  false,
		Favorite: false, Failed: false,
	}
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
