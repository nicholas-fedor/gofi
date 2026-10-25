// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	playlistsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/playlists"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/queue"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/radio"
	searchview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/search"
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
	artist media.Artist
	// album is the album, for a row of an album.
	album media.Album
	// station is the station, for a row of the Radio view.
	station radio.Station
	// track is the track, for a row of a track.
	track media.Track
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
	case vw.nowPlaying.Open:
		return playingRow(&m.state)
	case vw.settings != nil, vw.welcome != nil:
		return actionRow{}, false
	case vw.search.Showing():
		return searchRow(vw.search)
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
		return albumsActionRow(vw)
	case tabPlaylists:
		return listsRow(vw.lists)
	case tabTracks:
		row := rowOf(favorites.KindTrack)
		track, ok := vw.tracks.Focused()

		row.track = track

		return row, ok
	case tabArtists:
		return artistsRow(vw.artists)
	case tabRadio:
		listed, ok := vw.radio.Focused()
		if vw.browse.Showing() || !ok {
			return actionRow{}, false
		}

		row := rowOf(favorites.KindStation)

		row.station = listed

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
	item, _ := st.CurrentItem()
	if item.Source == "" {
		return actionRow{}, false
	}

	return itemRow(&item), true
}

// queueRow returns the entry under the Queue view's cursor as the row the keys act on.
//
// Parameters:
//   - st: the playback state whose queue shows.
//   - cursor: the Queue view's cursor.
//
// Returns:
//   - actionRow: the row.
//   - bool: whether the queue holds an entry.
func queueRow(st *playback.State, cursor *queue.State) (actionRow, bool) {
	if len(st.Queue) == 0 {
		return actionRow{}, false
	}

	return itemRow(&st.Queue[cursor.Position(st)].Item), true
}

// itemRow returns a queue item as the row the keys act on: its station for a radio stream, or
// its track.
//
// Parameters:
//   - item: the item.
//
// Returns:
//   - actionRow: the row.
func itemRow(item *playback.Item) actionRow {
	kind := favorites.KindTrack
	if item.Source == sources.RadioKey {
		kind = favorites.KindStation
	}

	row := rowOf(kind)

	row.item = new(*item)

	return row
}

// listsRow returns the row under the cursor of the Playlists view's detail: a favorite, a play,
// or a track. The list of playlists has no row the keys act on.
//
// Parameters:
//   - lists: the Playlists view.
//
// Returns:
//   - actionRow: the row.
//   - bool: whether the cursor is on a loaded row of a detail.
func listsRow(lists *playlistsview.State) (actionRow, bool) {
	focused, ok := lists.Focused()
	if !ok {
		return actionRow{}, false
	}

	row := rowOf(focused.Kind)

	row.track, row.favorite, row.play = focused.Track, focused.Favorite, focused.Play

	return row, true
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
		favorite: nil, play: nil, item: nil, track: media.Track{}, album: media.Album{}, artist: media.Artist{},
		station: radio.Station{}, kind: kind,
	}
}

// searchRow returns the match under the Search view's cursor as the row the favorite and add to
// playlist keys act on: an artist, an album or a track. A playlist is no such row.
//
// Parameters:
//   - state: the Search view.
//
// Returns:
//   - actionRow: the row.
//   - bool: whether the cursor is on an artist, an album or a track.
func searchRow(state *searchview.State) (actionRow, bool) {
	if artist, ok := state.FocusedArtist(); ok {
		row := rowOf(favorites.KindArtist)

		row.artist = artist

		return row, true
	}

	if album, ok := state.FocusedAlbum(); ok {
		row := rowOf(favorites.KindAlbum)

		row.album = album

		return row, true
	}

	if track, ok := state.FocusedTrack(); ok {
		row := rowOf(favorites.KindTrack)

		row.track = track

		return row, true
	}

	return actionRow{}, false
}
