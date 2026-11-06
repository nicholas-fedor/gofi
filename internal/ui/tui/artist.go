// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/ui/caption"
	tuiview "github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	albumsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/albums"
)

// openArtist shows an artist's albums. It makes the artist's source active and opens the Albums tab
// filtered to the artist. Then it asks for the first pages. The Search view closes without
// stopping, so esc can go back to its results.
//
// Parameters:
//   - artist: the artist, whose Source names the source to list and whose Ref filters it.
//
// Returns:
//   - tea.Cmd: the commands for the first pages of the artist's albums, or nil when the artist
//     has no Ref or comes from a source the TUI does not list.
func (m *Model) openArtist(artist *media.Artist) tea.Cmd {
	if artist.Ref == "" || !m.lineup.activate(artist.Source) {
		return nil
	}

	m.view.search.Hide()

	m.view.tab = tabAlbums
	m.view.albums.CloseDetail()
	m.view.albums.Filter(albumsview.Artist{Ref: artist.Ref, Name: artist.Name})
	m.view.albums.Show()

	return m.view.albums.Load()
}

// openAlbum opens an album's detail on its source, which becomes the active one. The Albums tab
// opens under it and lists the source from the top. The Playlists view's detail closes, so its key
// goes back to its listing.
//
// Parameters:
//   - album: the album, whose Source names the source to list.
//
// Returns:
//   - tea.Cmd: the commands that load the album's tracks and the source's first albums, or nil
//     when the TUI does not list its source.
func (m *Model) openAlbum(album *media.Album) tea.Cmd {
	if !m.lineup.activate(album.Source) {
		return nil
	}

	m.view.tab = tabAlbums
	m.view.lists.Close()

	cmd, _ := m.view.albums.Update(tuiview.OpenAlbumMsg{Album: *album})

	return cmd
}

// leaveArtist drops the artist filter and lists every album of the active source again, in a
// new generation. When the search the artist was opened from still holds its results, the
// Search view shows them again with the results in focus. Otherwise the full album list loads.
//
// Returns:
//   - tea.Cmd: the commands for the first pages of the full list, or nil when the Search view
//     shows.
func (m *Model) leaveArtist() tea.Cmd {
	m.view.albums.Filter(albumsview.Artist{Ref: "", Name: ""})
	m.lineup.bump()
	m.view.albums.Show()

	if m.view.search.Holds() {
		m.view.search.Resume()

		return nil
	}

	return m.view.albums.Load()
}

// crumbsOf returns the breadcrumb after the app name: the place of the part the main panel shows,
// as the part's [tuiview.View.Crumbs] gives it, or the first run's while it shows.
//
// Parameters:
//   - vw: the TUI state.
//
// Returns:
//   - []string: the parts of the breadcrumb, the last one being the current place.
func crumbsOf(vw *view) []string {
	part := vw.shownPart()
	if part == nil {
		return []string{caption.FirstRunLabel}
	}

	return part.Crumbs()
}
