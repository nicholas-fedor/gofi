// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	albumsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/albums"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/artists"
)

// loadMarks asks the favorites three questions:
//   - which of the rows the views hold are favorites, for the rows not asked about yet.
//   - whether the current item is one, when that was not asked yet.
//   - which of the queued radio streams are, while the Queue view shows.
//
// Returns:
//   - tea.Cmd: the questions, or nil when gofi keeps no favorites or nothing is left to ask.
func (m *Model) loadMarks() tea.Cmd {
	lib := m.opts.Favorites
	if lib == nil {
		return nil
	}

	marks := &m.view.marks

	return tea.Batch(
		marks.Ask(lib, m.wantedMarks(), m.run), marks.AskPlaying(lib, &m.state, m.run),
		marks.AskStreams(lib, queuedStreams(&m.view, &m.state), m.run),
	)
}

// wantedMarks returns the keys of the rows the views hold that show a favorite's mark: the
// Albums tab's albums, the album detail's album and tracks, the Tracks view's tracks, the Artists
// view's artists, albums and tracks, the tracks of a playlist's detail, the Queue view's tracks,
// and the Search view's albums and tracks.
//
// Returns:
//   - []favorites.Key: the keys, perhaps with some twice.
func (m *Model) wantedMarks() []favorites.Key {
	vw := &m.view

	var keys []favorites.Key

	for album := range vw.albums.Albums() {
		keys = append(keys, favorites.AlbumKey(&album))
	}

	keys = albumDetailKeys(keys, vw.albums)

	for track := range vw.lists.Tracks() {
		keys = append(keys, favorites.TrackKey(track.Source, track.Ref))
	}

	for track := range vw.tracks.Tracks() {
		keys = append(keys, favorites.TrackKey(track.Source, track.Ref))
	}

	keys = vw.searchKeys(queueKeys(keys, vw, &m.state))

	return artistsFavoriteKeys(keys, vw.artists)
}

// queueKeys appends the keys of the tracks the queue holds while the Queue view shows. It leaves
// out the queue's radio streams, which the marks find by their addresses as their stations first.
//
// Parameters:
//   - keys: the keys so far.
//   - vw: the TUI state.
//   - st: the playback state whose queue shows.
//
// Returns:
//   - []favorites.Key: keys with the queue's.
func queueKeys(keys []favorites.Key, vw *view, st *playback.State) []favorites.Key {
	if vw.tab != tabQueue {
		return keys
	}

	for i := range st.Queue {
		if item := &st.Queue[i].Item; !stations.IsStation(item) {
			keys = append(keys, favorites.TrackKey(item.Source, item.Ref))
		}
	}

	return keys
}

// queuedStreams returns the addresses of the radio streams the queue holds while the Queue view
// shows, which the marks mark as their stations.
//
// Parameters:
//   - vw: the TUI state.
//   - st: the playback state whose queue shows.
//
// Returns:
//   - []string: the addresses, or none while the Queue view does not show.
func queuedStreams(vw *view, st *playback.State) []string {
	if vw.tab != tabQueue {
		return nil
	}

	var urls []string

	for i := range st.Queue {
		if item := &st.Queue[i].Item; stations.IsStation(item) {
			urls = append(urls, item.Ref)
		}
	}

	return urls
}

// searchKeys appends the keys of the albums and tracks the Search view's results hold while it
// shows, which it marks.
//
// Parameters:
//   - keys: the keys so far.
//
// Returns:
//   - []favorites.Key: keys with the results'.
func (vw *view) searchKeys(keys []favorites.Key) []favorites.Key {
	if !vw.search.Showing() {
		return keys
	}

	for album := range vw.search.Albums() {
		keys = append(keys, favorites.AlbumKey(&album))
	}

	for track := range vw.search.Tracks() {
		keys = append(keys, favorites.TrackKey(track.Source, track.Ref))
	}

	return keys
}

// artistsFavoriteKeys appends the keys of the Artists view's rows: its artists, the picked
// artist's albums and the picked album's tracks.
//
// Parameters:
//   - keys: the keys so far.
//   - state: the Artists view.
//
// Returns:
//   - []favorites.Key: keys with the view's.
func artistsFavoriteKeys(keys []favorites.Key, state *artists.State) []favorites.Key {
	for artist := range state.Artists() {
		keys = append(keys, favorites.ArtistKey(&artist))
	}

	for album := range state.Albums() {
		keys = append(keys, favorites.AlbumKey(&album))
	}

	for track := range state.Tracks() {
		keys = append(keys, favorites.TrackKey(track.Source, track.Ref))
	}

	return keys
}

// albumDetailKeys appends the keys of the Albums view's album detail: its album and its tracks.
//
// Parameters:
//   - keys: the keys so far.
//   - albums: the Albums view.
//
// Returns:
//   - []favorites.Key: keys with the detail's, or keys alone while no detail shows.
func albumDetailKeys(keys []favorites.Key, albums *albumsview.State) []favorites.Key {
	album, ok := albums.Detail()
	if !ok {
		return keys
	}

	keys = append(keys, favorites.AlbumKey(&album))

	for _, track := range albums.DetailTracks() {
		keys = append(keys, favorites.TrackKey(track.Source, track.Ref))
	}

	return keys
}
