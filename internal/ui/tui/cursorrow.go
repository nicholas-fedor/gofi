// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/favorites"
	"github.com/nicholas-fedor/gofi/internal/history"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/radio"
)

// actionRow is the row under the cursor of the open view, which the favorite and add to playlist
// keys act on: a track, an album, an artist, a station, a row of Favorites or of Recently played,
// a queue entry, or the current item while the Now playing view shows.
type actionRow struct {
	// favorite is the row of Favorites, or nil.
	favorite *favorites.Favorite
	// play is the row of Recently played, or nil.
	play *history.Play
	// item is a queue item: the current one, which the Now playing view shows, or the one under
	// the Queue view's cursor, or nil.
	item *playback.Item
	// artist is the artist, for a row of an artist.
	artist sources.Artist
	// album is the album, for a row of an album.
	album sources.Album
	// station is the station, for a row of the Radio view.
	station radioStation
	// track is the track, for a row of a track.
	track sources.Track
	// kind is what the row is, or [favorites.AnyKind] for no row.
	kind favorites.Kind
}

// actionRow returns the row under the cursor of the open view of the compact and full layouts:
// the current item while the Now playing view shows it, a match of the Search view, an entry of
// the Queue view, or a row of the open tab.
//
// Returns:
//   - actionRow: the row.
//   - bool: whether the cursor is on a row the keys act on.
func (m *Model) actionRow() (actionRow, bool) {
	vw := &m.view

	switch {
	case vw.nowPlaying.open:
		return playingRow(&m.state)
	case vw.settings != nil, vw.welcome != nil:
		return actionRow{}, false
	case vw.searching:
		return vw.search.actionRow()
	case vw.tab == tabQueue:
		return queueRow(&m.state, vw.queue)
	default:
		return vw.tabRow()
	}
}

// tabRow returns the row under the cursor of the open tab of the compact and full layouts.
//
// Returns:
//   - actionRow: the row.
//   - bool: whether the cursor is on a row the keys act on.
func (vw *view) tabRow() (actionRow, bool) {
	switch vw.tab {
	case tabAlbums:
		return shelfRow(&vw.shelf)
	case tabPlaylists:
		return listsRow(vw.lists)
	case tabTracks:
		row := rowOf(favorites.KindTrack)
		track, ok := vw.tracks.tracks.row(vw.tracks.pos.cursor)

		row.track = track

		return row, ok
	case tabArtists:
		return vw.artists.actionRow()
	case tabRadio:
		if vw.radio.browseOpen || vw.radio.pos.cursor >= len(vw.radio.stations) {
			return actionRow{}, false
		}

		row := rowOf(favorites.KindStation)

		row.station = vw.radio.stations[vw.radio.pos.cursor]

		return row, true
	case tabQueue, tabSources:
		// The Queue view's entries are in the playback state, where actionRow finds them.
		return actionRow{}, false
	default:
		return actionRow{}, false
	}
}

// playingRow returns the current item as the row the keys act on: its station for a radio
// stream, or its track.
//
// Parameters:
//   - st: the playback state.
//
// Returns:
//   - actionRow: the row.
//   - bool: whether an item is current.
func playingRow(st *playback.State) (actionRow, bool) {
	item := queued(st)
	if item.Source == "" {
		return actionRow{}, false
	}

	return itemRow(item), true
}

// queueRow returns the entry under the Queue view's cursor as the row the keys act on.
//
// Parameters:
//   - st: the playback state whose queue shows.
//   - queue: the Queue view's cursor.
//
// Returns:
//   - actionRow: the row.
//   - bool: whether the queue holds an entry.
func queueRow(st *playback.State, queue *queueState) (actionRow, bool) {
	if len(st.Queue) == 0 {
		return actionRow{}, false
	}

	return itemRow(st.Queue[queue.position(st)].Item), true
}

// itemRow returns a queue item as the row the keys act on: its station for a radio stream, or
// its track.
//
// Parameters:
//   - item: the item.
//
// Returns:
//   - actionRow: the row.
func itemRow(item playback.Item) actionRow {
	kind := favorites.KindTrack
	if item.Source == radio.Name {
		kind = favorites.KindStation
	}

	row := rowOf(kind)

	row.item = &item

	return row
}

// shelfRow returns the row under the cursor of the Albums tab: the track under the album
// detail's cursor while it shows, or else the album under the list's or the grid's.
//
// Parameters:
//   - sh: the Albums tab's shelf.
//
// Returns:
//   - actionRow: the row.
//   - bool: whether the cursor is on a loaded row.
func shelfRow(sh *shelf) (actionRow, bool) {
	if sh.detail != nil {
		return detailCursorRow(sh.detail)
	}

	row := rowOf(favorites.KindAlbum)
	album, ok := sh.albums.row(sh.albumList.cursor)

	row.album = album

	return row, ok
}

// listsRow returns the row under the cursor of the Playlists view's detail: a favorite, a play,
// or a track. The list of playlists has no row the keys act on.
//
// Parameters:
//   - lists: the Playlists view's state.
//
// Returns:
//   - actionRow: the row.
//   - bool: whether the cursor is on a loaded row of a detail.
func listsRow(lists *playlistsState) (actionRow, bool) {
	if lists.shelf.detail == nil {
		return actionRow{}, false
	}

	return detailCursorRow(lists.shelf.detail)
}

// detailCursorRow returns the row under the cursor of an album or playlist detail: a favorite of
// Favorites, a play of Recently played, or a track.
//
// Parameters:
//   - detail: the detail.
//
// Returns:
//   - actionRow: the row.
//   - bool: whether the cursor is on a loaded row.
func detailCursorRow(detail *albumDetailState) (actionRow, bool) {
	at := detail.pos.cursor
	if at >= len(detail.tracks) {
		return actionRow{}, false
	}

	row := rowOf(favorites.KindTrack)

	row.track = detail.tracks[at]

	switch detail.builtin() {
	case favoritesRef:
		if at < len(detail.favorites) {
			row.favorite, row.kind = &detail.favorites[at], detail.favorites[at].Kind
		}
	case recentRef:
		if at < len(detail.plays.plays) {
			row.play = &detail.plays.plays[at]
			if row.play.Source == radio.Name {
				row.kind = favorites.KindStation
			}
		}
	default:
		// The row is a track of the album or the playlist.
	}

	return row, true
}

// actionRow returns the row under the cursor of the Artists view's column in focus: an artist,
// an album or a track.
//
// Returns:
//   - actionRow: the row.
//   - bool: whether the cursor is on a loaded row.
func (s *artistsState) actionRow() (actionRow, bool) {
	switch s.focus {
	case artistsPaneArtists:
		row := rowOf(favorites.KindArtist)
		artist, ok := s.artists.row(s.artistList.cursor)

		row.artist = artist

		return row, ok
	case artistsPaneAlbums:
		row := rowOf(favorites.KindAlbum)
		album, ok := s.albums.row(s.albumList.cursor)

		row.album = album

		return row, ok
	case artistsPaneTracks:
		if s.trackList.cursor >= len(s.tracks) {
			return actionRow{}, false
		}

		row := rowOf(favorites.KindTrack)

		row.track = s.tracks[s.trackList.cursor]

		return row, true
	default:
		return actionRow{}, false
	}
}

// rowOf returns a row of a kind that holds nothing yet, for its caller to fill.
//
// Parameters:
//   - kind: what the row is.
//
// Returns:
//   - actionRow: the row.
func rowOf(kind favorites.Kind) actionRow {
	return actionRow{
		favorite: nil, play: nil, item: nil, track: sources.Track{}, album: sources.Album{}, artist: sources.Artist{},
		station: radioStation{}, kind: kind,
	}
}
