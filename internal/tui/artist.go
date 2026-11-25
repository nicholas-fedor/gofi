// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// openArtist shows an artist's albums. It makes the artist's source active and opens the Albums tab,
// whose view lists the artist's albums. The Search view closes without stopping, so esc can go back
// to its results.
//
// Parameters:
//   - artist: the artist, whose Source names the source to list and whose Ref filters it.
//
// Returns:
//   - tea.Cmd: the commands for the first pages of the artist's albums, or nil when the artist
//     has no Ref or comes from a source the TUI does not list.
func (m *Model) openArtist(artist *catalog.Artist) tea.Cmd {
	if artist.Ref == "" || !m.lineup.Activate(artist.Source) {
		return nil
	}

	m.view.cover.Search().Hide()

	m.view.tabs.Select(panelview.TabAlbums)

	return m.view.tabs.Msg(panelview.TabAlbums, panelview.OpenArtistMsg{Artist: *artist})
}

// openAlbum opens an album's detail on its source, which becomes the active one. The Albums tab
// opens under it and lists the source from the top. The tabs' details close, so the Playlists
// key goes back to its listing.
//
// Parameters:
//   - album: the album, whose Source names the source to list.
//
// Returns:
//   - tea.Cmd: the commands that load the album's tracks and the source's first albums, or nil
//     when the TUI does not list its source.
func (m *Model) openAlbum(album *catalog.Album) tea.Cmd {
	if !m.lineup.Activate(album.Source) {
		return nil
	}

	m.view.tabs.Select(panelview.TabAlbums)

	closed := m.view.tabs.PartsAll(panelview.TabKeyMsg{})

	return tea.Batch(closed, m.view.tabs.Msg(panelview.TabAlbums, panelview.OpenAlbumMsg{Album: *album}))
}

// leaveArtist drops the artist filter and lists every album of the active source again, in a
// new generation. When the search the artist was opened from still holds its results, the
// Search view shows them again with the results in focus, over the albums that load under it.
//
// Returns:
//   - tea.Cmd: the commands for the first pages of the full list.
func (m *Model) leaveArtist() tea.Cmd {
	m.lineup.Bump()

	listed := m.view.tabs.PartsAll(panelview.ListingMsg{Why: panelview.Unfiltered})

	if m.view.cover.Search().Holds() {
		m.view.cover.Search().Resume()
	}

	return listed
}

// crumbsOf returns the breadcrumb after the app name: the place of the part the main panel shows,
// as the part's [panelview.View.Crumbs] gives it, or the first run's while it shows.
//
// Parameters:
//   - vw: the TUI state.
//
// Returns:
//   - []string: the parts of the breadcrumb, the last one being the current place.
func crumbsOf(vw *view) []string {
	part := vw.cover.ShownPart()
	if part == nil {
		return []string{caption.FirstRunLabel}
	}

	return part.Crumbs()
}
