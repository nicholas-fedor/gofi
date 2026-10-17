// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources"
	welcomedialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/welcome"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/nowplaying"
	searchview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/search"
	settingsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/settings"
)

// artistFilter is the artist whose albums the Albums tab lists, on the active source.
type artistFilter struct {
	// ref is the artist's Ref on the active source, for [sources.AlbumQuery], or "" when the
	// Albums tab lists every album.
	ref string
	// name is the artist's display name, which the breadcrumb ends with.
	name string
}

// set reports whether the filter picks an artist.
//
// Returns:
//   - bool: whether the Albums tab lists one artist's albums.
func (f artistFilter) set() bool {
	return f.ref != ""
}

// openArtist shows an artist's albums: it makes the artist's source active, opens the Albums tab
// filtered to the artist and asks for the first pages. The Search view closes without stopping,
// so esc can go back to its results.
//
// Parameters:
//   - artist: the artist, whose Source names the source to list and whose Ref filters it.
//
// Returns:
//   - tea.Cmd: the commands for the first pages of the artist's albums, or nil when the artist
//     has no Ref or comes from a source the TUI does not list.
func (m *Model) openArtist(artist *sources.Artist) tea.Cmd {
	if artist.Ref == "" || !m.lineup.activate(artist.Source) {
		return nil
	}

	m.view.search.Hide()

	m.view.tab = tabAlbums
	m.view.shelf.detail = nil
	m.view.artist = artistFilter{ref: artist.Ref, name: artist.Name}
	m.showSource()

	return m.loadAlbums()
}

// leaveArtist drops the artist filter and lists every album of the active source again, in a
// new generation. When the search the artist was opened from still holds its results, the
// Search view shows them again with the results in focus. Otherwise the full album list loads.
//
// Returns:
//   - tea.Cmd: the commands for the first pages of the full list, or nil when the Search view
//     shows.
func (m *Model) leaveArtist() tea.Cmd {
	m.view.artist = artistFilter{ref: "", name: ""}
	m.lineup.bump()
	m.showSource()

	if m.view.search.Holds() {
		m.view.search.Resume(searchRows(m.height))

		return nil
	}

	return m.loadAlbums()
}

// crumbsOf returns the breadcrumb after the app name: the open view, then the artist while the
// Albums tab lists one artist's albums, then the album or the playlist while its detail shows, or
// Browse while it shows in the Radio view. The Artists view ends it with the artist under its cursor. The Search,
// Now playing and Settings views name themselves while they show in the open view's place,
// Settings with the section under its list's cursor, and so does the first run.
//
// Parameters:
//   - vw: the TUI state.
//
// Returns:
//   - []string: the parts of the breadcrumb, the last one being the current place.
func crumbsOf(vw *view) []string {
	if crumbs, ok := coverCrumbs(vw); ok {
		return crumbs
	}

	crumbs := []string{vw.tab.title()}

	switch {
	case vw.tab == tabArtists:
		return vw.artists.Crumbs()
	case vw.tab == tabPlaylists:
		// The playlist's name follows the view's while its detail shows.
	case vw.tab != tabAlbums:
		return append(crumbs, radioCrumbs(vw)...)
	case vw.artist.set():
		crumbs = append(crumbs, vw.artist.name)
	default:
		// Every album of the active source shows.
	}

	if detail := vw.openShelf().detail; detail != nil {
		crumbs = append(crumbs, detail.album.Title)
	}

	return crumbs
}

// coverCrumbs returns the breadcrumb of a view that shows in place of the open view: the first
// run, the Search view, the Now playing view, or the Settings view with its section.
//
// Parameters:
//   - vw: the TUI state.
//
// Returns:
//   - []string: the parts of the breadcrumb.
//   - bool: whether such a view shows.
func coverCrumbs(vw *view) ([]string, bool) {
	switch {
	case vw.welcome != nil:
		return []string{welcomedialog.Crumb}, true
	case vw.search.Showing():
		return []string{searchview.Title}, true
	case vw.nowPlaying.Open:
		return []string{nowplaying.Title}, true
	case vw.settings != nil:
		return []string{settingsview.Title, vw.settings.Crumb()}, true
	default:
		return nil, false
	}
}
