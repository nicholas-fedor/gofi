// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strconv"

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

// tab is one of the library sections in the tab strip.
type tab int

// tabSpec is one tab of the strip and the sidebar: what it is called, what the sidebar counts while
// it shows, and its view, which the TUI opens, sizes, keys, draws and asks for its row.
type tabSpec struct {
	// part is the tab's view, or nil until the TUI registers it.
	part panelview.View
	// title is the tab's name in the strip, the sidebar and the breadcrumb.
	title string
	// icon is the glyph the sidebar shows before the name, or "" for none.
	icon string
	// find is the kind of match a find in the view asks for, when finds is true.
	find catalog.Kind
	// count is what the sidebar counts for each source while the view shows.
	count sourcelist.CountKind
	// kind is the tab.
	kind tab
	// finds reports whether the view has a find.
	finds bool
	// browses reports whether the tab's part lists the active source, so a new generation opens
	// it again while it shows.
	browses bool
}

// Tabs, in the order of the tab strip and the sidebar. Their number is the key that opens them.
const (
	// tabArtists browses artists.
	tabArtists tab = iota + 1
	// tabAlbums lists albums.
	tabAlbums
	// tabTracks lists tracks.
	tabTracks
	// tabPlaylists lists the playlists of one source.
	tabPlaylists
	// tabQueue shows the play queue.
	tabQueue
	// tabRadio lists radio stations.
	tabRadio
	// tabSources lists music sources.
	tabSources
)

// tabSpecs returns every tab, in the order of the strip and the sidebar.
//
// Returns:
//   - []tabSpec: the tabs.
func tabSpecs() []tabSpec {
	return append(browsingTabs(), ownTabs()...)
}

// browsingTabs returns the tabs that browse a source, in strip order: Artists, Albums, Tracks
// and Playlists.
//
// Returns:
//   - []tabSpec: the tabs.
func browsingTabs() []tabSpec {
	return []tabSpec{
		{
			part:  nil,
			title: artists.Title, icon: style.IconArtists,
			find: catalog.KindArtists, count: sourcelist.CountArtists, kind: tabArtists, finds: true, browses: true,
		},
		{
			part:  nil,
			title: albumsview.Title, icon: style.IconAlbums, find: catalog.KindAlbums, count: sourcelist.CountAlbums,
			kind: tabAlbums, finds: true, browses: false,
		},
		{
			part:  nil,
			title: tracks.Title, icon: style.IconTracks, find: catalog.KindTracks, count: sourcelist.CountTracks,
			kind: tabTracks, finds: true, browses: true,
		},
		{
			part:  nil,
			title: playlistsview.Title, icon: style.IconPlaylists, find: catalog.KindPlaylists,
			count: sourcelist.CountPlaylists, kind: tabPlaylists, finds: true, browses: false,
		},
	}
}

// ownTabs returns the tabs that show what gofi itself keeps, in strip order: the Queue, Radio
// and Sources views.
//
// Returns:
//   - []tabSpec: the tabs.
func ownTabs() []tabSpec {
	return []tabSpec{
		{
			part: nil, title: queue.Title, icon: style.IconQueue, find: catalog.KindAll,
			count: sourcelist.CountAlbums, kind: tabQueue, finds: false, browses: false,
		},
		{
			part:  nil,
			title: radio.Title, icon: style.IconRadio, find: catalog.KindAll, count: sourcelist.CountAlbums,
			kind: tabRadio, finds: false, browses: false,
		},
		{
			part: nil,
			// The sidebar heads its sources with the Sources view, so it shows no icon.
			title: sourcesview.Title, icon: "", find: catalog.KindAll, count: sourcelist.CountAlbums, kind: tabSources,
			finds: false, browses: false,
		},
	}
}

// spec returns what a tab is, from the table the view keeps.
//
// Parameters:
//   - t: the tab.
//
// Returns:
//   - tabSpec: the tab's entry, or the zero tabSpec for no tab.
func (vw *view) spec(t tab) tabSpec {
	for i := range vw.tabs {
		if vw.tabs[i].kind == t {
			return vw.tabs[i]
		}
	}

	return tabSpec{}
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

	if count := vw.spec(vw.tab).count; count != 0 {
		return count
	}

	return sourcelist.CountAlbums
}

// key returns the key that opens the tab.
//
// Returns:
//   - string: the tab's number.
func (t tab) key() string {
	return strconv.Itoa(int(t))
}

// tabs returns every tab in strip order, which is the order of their numbers.
//
// Returns:
//   - []tab: the tabs.
func tabs() []tab {
	every := make([]tab, 0, int(tabSources))

	for each := tabArtists; each <= tabSources; each++ {
		every = append(every, each)
	}

	return every
}
