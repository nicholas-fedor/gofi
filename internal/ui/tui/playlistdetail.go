// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/nowplaying"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// Playlist detail, from the 120x36 playlist detail board.
const (
	// detailChannelWidth is the most cells the Channel or Artist column of a playlist's tracks
	// takes, before the length. A narrower panel gives it half the room between the title and the
	// length.
	detailChannelWidth = 34
	// loadingVideosCopy follows style.GlyphLoading while a YouTube playlist's videos load. No board
	// shows it.
	loadingVideosCopy = " loading videos"
)

// detailTable lays out the track columns of the album detail, or the columns of a playlist's
// detail.
//
// Parameters:
//   - area: the part of the panel the table takes.
//   - detail: the view's state, which says whether it shows a playlist.
//   - numbers: the numbers the tracks show, in order.
//
// Returns:
//   - table.Table: the columns and the marker column, with no rows.
func detailTable(area *layout.Rect, detail *albumDetailState, numbers []string) table.Table {
	if detail.playlist {
		return playlistTrackTable(area, numbers, detail)
	}

	return detailTrackTable(area, numbers)
}

// playlistTrackTable lays out the columns of a playlist's detail: the number, the title and the
// length as the album detail lays them out, and the track's artist between the title and the
// length, detailChannelWidth cells wide, or half the room between them in a narrower panel. The
// artist's column reads Channel for a YouTube playlist, whose videos name their channels, and
// Artist for any other. One of gofi's own playlists, Favorites and Recently played add a Source
// column between the artist and the length, which names each row's source, taking its room from
// the artist. Favorites and Recently played head the # column with nothing, since it shows each
// row's icon, and Recently played says when each play started in place of the length.
//
// Parameters:
//   - area: the part of the panel the table takes.
//   - numbers: the numbers the tracks show, in playlist order.
//   - detail: the view's state, whose playlist's source names the columns.
//
// Returns:
//   - table.Table: the columns, in the order of a row's cells, and the marker column, with no rows.
func playlistTrackTable(area *layout.Rect, numbers []string, detail *albumDetailState) table.Table {
	tbl := detailTrackTable(area, numbers)
	number, title, length := tbl.Columns[0], tbl.Columns[1], tbl.Columns[2]

	switch detail.builtin() {
	case recentRef:
		number.Title = ""
		length = table.Column{
			Title: playedTitle, Col: area.Col + area.Width - 1 - playedWidth, Width: playedWidth, AlignRight: true,
		}
	case favoritesRef:
		number.Title = ""
	default:
		// The other playlists number their tracks and give their lengths.
	}

	artistTitle := trackSortLabel
	if accounts.PlaysVideos(detail.album.Source) {
		artistTitle = "Channel"
	}

	width := max(min(detailChannelWidth, title.Width/layout.Halves), 0)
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

	artist := table.Column{Title: artistTitle, Col: end - layout.Margin - width, Width: width, AlignRight: false}

	title.Width = max(artist.Col-layout.Margin-title.Col, 0)
	tbl.Columns = append(append([]table.Column{number, title, artist}, origin...), length)

	return tbl
}

// detailRow returns the table row of a track of the album detail, or of a playlist's detail,
// which shows its artist, or its channel, before its length. A gofi playlist's entry shows the
// name of its source before its length, and one that cannot play is dimmed, its source naming
// why. Another playlist's track that does not play in full is dimmed, with why in place of its
// channel or artist: unavailable for one its source found cannot play or blocks, and preview
// only for a SoundCloud track served as a preview alone. A playlist's track shows the playing
// marker only while the current item was queued from the playlist. Favorites and Recently played
// show their rows as builtinRow gives them.
//
// Parameters:
//   - detail: the view's state, which says whether it shows a playlist.
//   - at: the track's place in the view.
//   - number: the number the track shows, such as 6 or 2-6.
//   - playing: the current item, or the zero item.
//
// Returns:
//   - table.Row: the row, marked when the item plays the track.
func detailRow(detail *albumDetailState, at int, number string, playing *playback.Item) table.Row {
	if detail.builtin() != "" {
		return builtinRow(detail, at, number, playing)
	}

	track := &detail.tracks[at]
	row := detailTrackRow(number, track, playing)

	if detail.playlist && !playsFromPlaylist(playing, &detail.album) {
		row.Playing = false
	}

	switch {
	case detail.entries != nil:
		row.Cells = []string{number, track.Title, track.Artist, detailOrigin(detail, at), format.Length(track.Duration)}
		row.Pending = detail.entries[at].Availability != playlists.Available
	case detail.playlist && isGone(detail.gone, track):
		why := availabilityOf(detail.gone, track).String()

		row.Cells = []string{number, track.Title, why, format.Length(track.Duration)}
		row.Pending = true
	case detail.playlist:
		row.Cells = []string{number, track.Title, track.Artist, format.Length(track.Duration)}
	default:
		// An album's track shows its number, title and length.
	}

	return row
}

// detailOrigin returns the name of the source of a gofi playlist's entry, or why it cannot play.
//
// Parameters:
//   - detail: the view's state.
//   - at: the entry's place.
//
// Returns:
//   - string: the name, or "" while the names are not known.
func detailOrigin(detail *albumDetailState, at int) string {
	if at >= len(detail.origins) {
		return ""
	}

	return detail.origins[at]
}

// detailLoadingCopy returns the copy after the loading glyph while the detail's tracks load.
//
// Parameters:
//   - detail: the view's state, which says whether it shows a playlist.
//
// Returns:
//   - string: loadingVideosCopy for a YouTube playlist, or table.LoadingTracks.
func detailLoadingCopy(detail *albumDetailState) string {
	if detail.playlist && accounts.PlaysVideos(detail.album.Source) {
		return loadingVideosCopy
	}

	return table.LoadingTracks
}

// playlistFooter describes the tracks of a playlist's detail that show, such as 1–15 of 412,
// for its bottom border.
//
// Parameters:
//   - detail: the view's state.
//   - visible: how many tracks fit in the panel.
//
// Returns:
//   - string: the range, or "" while no track has loaded.
func playlistFooter(detail *albumDetailState, visible int) string {
	count := len(detail.tracks)
	offset := paging.Scrolled(detail.pos.Offset, detail.pos.Cursor, visible, count)

	return paging.RangeText(offset, visible, count, format.Thousands(count))
}

// openPlaylist opens the detail of the playlist under the Playlists view's cursor and asks its
// source for the playlist's tracks, under the view's generation.
//
// Returns:
//   - tea.Cmd: the command that loads the tracks, or nil when the view lists no source or the
//     cursor is on no loaded playlist.
func (m *Model) openPlaylist() tea.Cmd {
	lists := m.view.lists

	playlist, ok := lists.shelf.albums.Row(lists.shelf.albumList.Cursor)
	if !ok {
		return nil
	}

	lists.shelf.detail = newAlbumDetail(&playlist, m.ctrl, m.call)
	lists.shelf.detail.playlist = true
	lists.shelf.detail.now = m.view.now
	lists.shelf.detail.gone = m.unavailable
	lists.shelf.detail.resize(panelHeight(m.height))

	return m.reloadPlaylist()
}

// reloadPlaylist asks the Playlists view's source for the tracks of its open playlist detail,
// under the view's generation: the entries of one of gofi's own playlists, each with whether it
// can still play, or another source's tracks.
//
// Returns:
//   - tea.Cmd: the command, which delivers an albumTracksMsg, or nil while no detail shows.
func (m *Model) reloadPlaylist() tea.Cmd {
	lists := m.view.lists
	detail := lists.shelf.detail

	src, ok := m.lineup.playlistSource(lists.key)
	if detail == nil || !ok {
		return nil
	}

	ctx, gen := lists.generation()

	if mine, ok := src.Lists.(ownLists); ok && builtIn(detail.album.Ref) {
		detail.start(gen)

		return loadBuiltin(ctx, gen, mine, &detail.album)
	}

	if own := m.ownPlaylists(&src); own != nil {
		detail.start(gen)

		return loadOwnEntries(ctx, gen, own, &detail.album)
	}

	return detail.load(ctx, gen, src.Lists.PlaylistTracks)
}

// landPlaylist takes in the tracks the Playlists view's detail asked for. An answer for the open
// playlist and the view's generation sets the source's status, and its failure is logged, except
// for one of gofi's own playlists that a command deleted, whose detail closes. The entries of a
// gofi playlist get the names of their sources. Other answers are stale and dropped.
//
// Parameters:
//   - msg: the tracks, or why they could not be loaded.
func (m *Model) landPlaylist(msg *albumTracksMsg) {
	lists := m.view.lists
	if lists.shelf.detail == nil || !lists.shelf.detail.land(msg) {
		return
	}

	if errors.Is(msg.err, playlists.ErrNoPlaylist) {
		lists.shelf.detail = nil

		return
	}

	m.lineup.noted(msg.key, msg.err)

	if msg.err != nil {
		m.log.Warn().Err(msg.err).Str("source", msg.key).Msg("could not load playlist")

		return
	}

	detail := lists.shelf.detail

	switch {
	case detail.entries != nil:
		detail.origins = entryOrigins(detail.entries, m.view.lineup)
	case detail.builtin() == favoritesRef:
		detail.origins = favoriteOrigins(detail.favorites, m.view.lineup)
	case detail.builtin() == recentRef:
		detail.origins = playOrigins(&detail.plays, m.view.lineup)
	default:
		// The other playlists' tracks all play from the playlist's source.
	}
}

// keepPlaylistRow gives the open playlist detail the playlist's row as a new listing gives it,
// such as a gofi playlist renamed by a command, so its title and the breadcrumb follow.
//
// Parameters:
//   - lists: the Playlists view's state.
func keepPlaylistRow(lists *playlistsState) {
	detail := lists.shelf.detail
	if detail == nil {
		return
	}

	at, ok := lists.shelf.albums.Find(func(row *sources.Album) bool { return row.Ref == detail.album.Ref })
	if !ok {
		return
	}

	if row, ok := lists.shelf.albums.Row(at); ok {
		detail.album = row
	}
}
