// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Playlist detail, from the 120x36 playlist detail board.
const (
	// channelWidth is the most cells the Channel or Artist column of a playlist's tracks takes,
	// before the length. A narrower panel gives it half the room between the title and the length.
	channelWidth = 34
	// sourceWidth is the width of the Source column, which holds source removed.
	sourceWidth = 14
	// playlistHelpTitle heads the keys that edit one of the user's playlists in the help overlay.
	playlistHelpTitle = "PLAYLIST"
	// favoritesHelpTitle heads the key of Favorites in the help overlay.
	favoritesHelpTitle = "FAVORITES"
	// artistTitle heads the column of a playlist's tracks' artists.
	artistTitle = "Artist"
	// channelTitle heads the column of a YouTube playlist's videos' channels.
	channelTitle = "Channel"
	// loadingVideosCopy follows style.GlyphLoading while a YouTube playlist's videos load. No
	// board shows it.
	loadingVideosCopy = " loading videos"
)

// Copy and layout of the Recently played detail, from its board.
const (
	// playedTitle heads the column of when each play started.
	playedTitle = "Played"
	// playedWidth is the width of the Played column, which holds 14 Aug 2025.
	playedWidth = 11
	// playsNoun counts the plays in the detail's meta row, as in 1,204 plays.
	playsNoun = "play"
	// noPlaysCopy is the one row of a history with no plays. No board shows it.
	noPlaysCopy = "No plays yet"
	// minutesPerHour is the minutes in an hour, which a playlist's length counts in.
	minutesPerHour = 60
)

// heldBack reports whether the cursor of a playlist's detail is on a track its source lists but
// does not play in full, such as a SoundCloud preview.
//
// Enter leaves such a track alone. A YouTube video found unavailable is not one: enter plays from
// the next video that can play.
//
// Returns:
//   - bool: whether enter plays nothing.
func (d *Detail) heldBack() bool {
	videos := accounts.DeclarationOf(d.album.Source, d.kinds).PlaysVideos

	return !videos && d.list.Pos.Cursor < len(d.list.Tracks) &&
		library.IsGone(d.gone, &d.list.Tracks[d.list.Pos.Cursor])
}

// Draw draws the playlist detail panel as the album detail draws an album.
//
// The playlist's thumbnail, its owner and its videos or tracks go in the album's places, and the
// range of the tracks that show goes in the bottom border. The rows of gofi's own lists name their
// sources, and Favorites and Recently played show each row's kind and say when they hold nothing.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - frame: the playback state, whose current item marks the track that plays from the playlist,
//     which tracks are favorites, and the covers.
//   - pal: the styles to draw with.
func (d *Detail) Draw(cv *canvas.Canvas, area *layout.Rect, frame *view.Frame, pal *style.Palette) {
	cover := frame.Covers.Cover(d.album.Source, d.album.Ref, detail.Tile(), pal.Theme.Color(theme.Background))
	numbers := d.numbers()
	playing, _ := frame.Playback.CurrentItem()
	empty := ""

	if d.builtin() != "" {
		empty = builtinEmptyCopy(d)
	}

	page := detail.Page{
		Cover:   cover,
		List:    &d.list,
		Columns: func(part *layout.Rect) table.Table { return trackTable(part, numbers, d) },
		Row: func(at int) table.Row {
			row := detailRow(d, at, numbers[at], &playing)

			row.Favorite = d.marked(at, frame.Marks)

			return row
		},
		Title:      d.album.Title,
		Footer:     footer(d, detail.TrackRows(area.Height)),
		Picked:     caption.Selected(d.list.Selection.Len()),
		Artist:     d.album.Artist,
		ArtistLink: nil,
		Meta:       meta(d),
		Encoding:   caption.Encoding(detail.SharedFormat(d.list.Tracks)),
		Hint:       detailHint(d),
		Loading:    loadingText(d),
		Empty:      empty,
		Favorite:   false,
	}

	detail.DrawPage(cv, area, &page, pal)
}

// meta returns the meta row of a playlist's detail: its track or video count and its length in
// hours and minutes, or what Favorites or Recently played holds.
//
// Parameters:
//   - open: the detail's state.
//
// Returns:
//   - string: the known parts, joined by [detail.MetaSeparator].
func meta(open *Detail) string {
	if open.builtin() != "" {
		return builtinMeta(open)
	}

	count, length := detail.Totals(&open.album, &open.list)
	parts := []string{caption.PlaylistCount(open.album.Source, count, open.kinds), LengthText(length)}

	return strings.Join(
		slices.DeleteFunc(parts, func(part string) bool { return part == "" }), detail.MetaSeparator,
	)
}

// trackTable lays out the columns of a playlist's detail.
//
// The number, the title and the length are as the album detail lays them out. The track's artist
// goes between the title and the length, 34 cells wide, or half the room between them in a narrower
// panel. The artist's column reads Channel for a YouTube playlist, whose videos name their
// channels, and Artist for any other. One of gofi's own playlists, Favorites and Recently played
// add a Source column between the artist and the length. It names each row's source and takes its
// room from the artist. Favorites and Recently played head the # column with nothing, since it
// shows each row's icon. Recently played says when each play started in place of the length.
//
// Parameters:
//   - area: the part of the panel the table takes.
//   - numbers: the numbers the tracks show, in playlist order.
//   - open: the detail's state, whose playlist's source names the columns.
//
// Returns:
//   - table.Table: the columns, in the order of a row's cells, and the marker column, with no
//     rows.
func trackTable(area *layout.Rect, numbers []string, open *Detail) table.Table {
	tbl := detail.TrackTable(area, numbers)
	number, title, length := tbl.Columns[0], tbl.Columns[1], tbl.Columns[2]

	switch open.builtin() {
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
	if accounts.DeclarationOf(open.album.Source, open.kinds).PlaysVideos {
		artistName = channelTitle
	}

	width := max(min(channelWidth, title.Width/layout.Halves), 0)
	end := length.Col

	var origin []table.Column

	if open.sourced() {
		from := table.Column{
			Title: caption.SourceLabel, Col: end - layout.Margin - sourceWidth, Width: sourceWidth,
			AlignRight: false,
		}

		origin, end = []table.Column{from}, from.Col
		width = max(min(width, (end-title.Col)/layout.Halves), 0)
	}

	artist := table.Column{Title: artistName, Col: end - layout.Margin - width, Width: width, AlignRight: false}

	title.Width = max(artist.Col-layout.Margin-title.Col, 0)
	tbl.Columns = append(append([]table.Column{number, title, artist}, origin...), length)

	return tbl
}

// detailRow returns the table row of a track of a playlist's detail, which shows its artist, or its
// channel, before its length.
//
// A gofi playlist's entry shows the name of its source before its length. One that cannot play is
// dimmed, and its source names why. Another playlist's track that does not play in full is dimmed,
// with why in place of its channel or artist: unavailable for one its source found cannot play or
// blocks, and preview only for a SoundCloud track served as a preview alone. A playlist's track
// shows the playing marker only while the current item was queued from the playlist. Favorites and
// Recently played show their own rows: the icon, the title, the artist, the source, and the length
// or when the track played.
//
// Parameters:
//   - open: the detail's state.
//   - at: the track's place in the detail.
//   - number: the number the track shows, such as 6 or 2-6.
//   - playing: the current item, or the zero item.
//
// Returns:
//   - table.Row: the row, marked when the item plays the track.
func detailRow(open *Detail, at int, number string, playing *queue.Item) table.Row {
	if open.builtin() != "" {
		return builtinRow(open, at, number, playing)
	}

	track := &open.list.Tracks[at]
	row := detail.TrackRow(number, track, playing.IsTrack(track))

	if !playing.IsFrom(library.OriginOf(&open.album)) {
		row.Playing = false
	}

	switch {
	case open.entries != nil:
		row.Cells = []string{number, track.Title, track.Artist, detailOrigin(open, at), format.Length(track.Duration)}
		row.Pending = open.entries[at].Availability != availability.Available
	case library.IsGone(open.gone, track):
		why := library.AvailabilityOf(open.gone, track).String()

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
//   - open: the detail's state.
//   - at: the row's place.
//
// Returns:
//   - string: the name, or "" while the names are not known.
func detailOrigin(open *Detail, at int) string {
	if at >= len(open.origins) {
		return ""
	}

	return open.origins[at]
}

// footer describes the tracks of a playlist's detail that show, such as 1–15 of 412, for its
// bottom border.
//
// Parameters:
//   - open: the detail's state.
//   - visible: how many tracks fit in the panel.
//
// Returns:
//   - string: the range, or "" while no track has loaded.
func footer(open *Detail, visible int) string {
	count := len(open.list.Tracks)
	offset := paging.Scrolled(open.list.Pos.Offset, open.list.Pos.Cursor, visible, count)

	return paging.RangeText(offset, visible, count, format.Thousands(count))
}

// loadingText returns the copy after the loading glyph while the detail's tracks load.
//
// Parameters:
//   - open: the detail's state.
//
// Returns:
//   - string: " loading videos" for a playlist of videos, such as YouTube's, or
//     [table.LoadingTracks].
func loadingText(open *Detail) string {
	if accounts.DeclarationOf(open.album.Source, open.kinds).PlaysVideos {
		return loadingVideosCopy
	}

	return table.LoadingTracks
}

// playOrigins names the source of each play as the Recently played detail shows it: the source's
// name as the sidebar lists it, or why the play cannot play.
//
// Parameters:
//   - plays: the plays.
//   - name: names a source as the sidebar lists it.
//
// Returns:
//   - []string: one name per play.
func playOrigins(plays *library.Plays, name func(key string) string) []string {
	origins := make([]string, 0, len(plays.Plays))

	for i := range plays.Plays {
		found := availability.Available
		if i < len(plays.Found) {
			found = plays.Found[i]
		}

		origins = append(origins, originName(found, plays.Plays[i].Source, name))
	}

	return origins
}

// playIcon returns the icon of a play: a station's for a station's play and a track's for any
// other, as the sidebar shows the Radio and Tracks views.
//
// Parameters:
//   - key: the key of the play's source.
//
// Returns:
//   - string: the icon.
func playIcon(key string) string {
	if key == source.RadioKey {
		return style.IconRadio
	}

	return style.IconTracks
}

// LengthText formats a playlist's length in hours and minutes, as the playlist detail and the
// delete dialog show it.
//
// It reads such as 27 h 48 min, or 48 min under an hour and 3 h on the hour. A length under a
// minute counts as a minute.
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
