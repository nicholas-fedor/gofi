// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	albumsview "github.com/nicholas-fedor/gofi/internal/tui/panel/albums"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/artists"
	playlistsview "github.com/nicholas-fedor/gofi/internal/tui/panel/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio"
	sourcesview "github.com/nicholas-fedor/gofi/internal/tui/panel/sources"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/tracks"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// tabPart is one tab of the strip and the sidebar with its view, which the TUI opens, sizes, keys,
// draws and asks for its row.
type tabPart struct {
	// part is the tab's view, or nil until the TUI registers it.
	part panelview.View
	// tab is what the tab is.
	tab panelview.Tab
}

// tabSpecs returns every tab, in the order of the strip and the sidebar.
//
// Returns:
//   - []tabPart: the tabs.
func tabSpecs() []tabPart {
	return append(browsingTabs(), ownTabs()...)
}

// browsingTabs returns the tabs that browse a source, in strip order: Artists, Albums, Tracks
// and Playlists.
//
// Returns:
//   - []tabPart: the tabs.
func browsingTabs() []tabPart {
	return []tabPart{
		{
			part: nil,
			tab: panelview.Tab{
				Title: artists.Title, Icon: style.IconArtists, Find: catalog.KindArtists,
				Count: sourcelist.CountArtists, Number: panelview.TabArtists, Finds: true, Browses: true,
			},
		},
		{
			part: nil,
			tab: panelview.Tab{
				Title: albumsview.Title, Icon: style.IconAlbums, Find: catalog.KindAlbums,
				Count: sourcelist.CountAlbums, Number: panelview.TabAlbums, Finds: true, Browses: false,
			},
		},
		{
			part: nil,
			tab: panelview.Tab{
				Title: tracks.Title, Icon: style.IconTracks, Find: catalog.KindTracks, Count: sourcelist.CountTracks,
				Number: panelview.TabTracks, Finds: true, Browses: true,
			},
		},
		{
			part: nil,
			tab: panelview.Tab{
				Title: playlistsview.Title, Icon: style.IconPlaylists, Find: catalog.KindPlaylists,
				Count: sourcelist.CountPlaylists, Number: panelview.TabPlaylists, Finds: true, Browses: false,
			},
		},
	}
}

// ownTabs returns the tabs that show what gofi itself keeps, in strip order: the Queue, Radio
// and Sources views.
//
// Returns:
//   - []tabPart: the tabs.
func ownTabs() []tabPart {
	return []tabPart{
		{
			part: nil,
			tab: panelview.Tab{
				Title: queue.Title, Icon: style.IconQueue, Find: catalog.KindAll, Count: sourcelist.CountAlbums,
				Number: panelview.TabQueue, Finds: false, Browses: false,
			},
		},
		{
			part: nil,
			tab: panelview.Tab{
				Title: radio.Title, Icon: style.IconRadio, Find: catalog.KindAll, Count: sourcelist.CountAlbums,
				Number: panelview.TabRadio, Finds: false, Browses: false,
			},
		},
		{
			part: nil,
			// The sidebar heads its sources with the Sources view, so it shows no icon.
			tab: panelview.Tab{
				Title: sourcesview.Title, Icon: "", Find: catalog.KindAll, Count: sourcelist.CountAlbums,
				Number: panelview.TabSources, Finds: false, Browses: false,
			},
		},
	}
}

// spec returns what a tab is, from the table the view keeps.
//
// Parameters:
//   - t: the tab.
//
// Returns:
//   - tabPart: the tab's entry, or the zero tabPart for no tab.
func (vw *view) spec(t panelview.TabNumber) tabPart {
	for i := range vw.tabs {
		if vw.tabs[i].tab.Number == t {
			return vw.tabs[i]
		}
	}

	return tabPart{}
}

// countKind returns what the sidebar counts for each source while vw shows:
//   - the artists in the Artists view.
//   - the albums in the Albums view and an album's detail.
//   - the tracks in the Tracks view.
//   - the playlists in the Playlists view and a playlist's detail.
//
// The views that list no one kind count albums. Those are the Queue, Radio and Sources views and
// the views that show in the open view's place, such as Search, Now playing and Settings.
//
// Returns:
//   - countKind: what to count.
func (vw *view) countKind() sourcelist.CountKind {
	if tabHidden(vw) {
		return sourcelist.CountAlbums
	}

	if count := vw.spec(vw.tab).tab.Count; count != 0 {
		return count
	}

	return sourcelist.CountAlbums
}
