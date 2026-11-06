// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	tuiview "github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	albumsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/albums"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/artists"
	playlistsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/playlists"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/radio"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/tracks"
)

// tabSpec is one tab of the strip and the sidebar: what it is called and how the TUI opens,
// keys and draws it. A tab whose view is a registered part is opened, sized, keyed, drawn and
// asked for its row through the part. A function left nil means the tab has nothing of that kind.
type tabSpec struct {
	// part is the tab's view, or nil for a view the functions below drive.
	part tuiview.View
	// ready readies the view as the tab opens, or is nil for a view that keeps its state.
	ready func(m *Model) tea.Cmd
	// reopen lists the active source again after a new generation, or is nil for a view that
	// lists no source of its own.
	reopen func(m *Model) tea.Cmd
	// viewKey takes the keys the view binds before the global keys do, or is nil.
	viewKey func(m *Model, key string) (tea.Cmd, bool)
	// key takes the keys the global keys leave, or is nil.
	key func(m *Model, key string) tea.Cmd
	// sourceKey takes the keys that change the source the view lists, or is nil for a view that
	// lists no source.
	sourceKey func(m *Model, key string) (tea.Cmd, bool)
	// sorts reports whether the sort menu opens over the view, or is nil for a view without one.
	sorts func(m *Model) bool
	// sortNames returns the entries of the view's sort menu, in order, or is nil for a view
	// without one.
	sortNames func(m *Model) []string
	// sortChosen lists the view as the sort menu's entry at a place says, or is nil for a view
	// without a sort menu.
	sortChosen func(m *Model, at int) tea.Cmd
	// row returns the row under the cursor that the shared keys act on, or is nil for a view whose
	// rows the shared keys find elsewhere.
	row func(vw *view) (tuiview.Row, bool)
	// draw draws the view's panel.
	draw func(cv *canvas.Canvas, area *layout.Rect, st *playback.State, vw *view, pal *style.Palette)
	// title is the tab's name in the strip, the sidebar and the breadcrumb.
	title string
	// icon is the glyph the sidebar shows before the name, or "" for none.
	icon string
	// find is the kind of match a find in the view asks for, when finds is true.
	find media.Kind
	// count is what the sidebar counts for each source while the view shows.
	count countKind
	// kind is the tab.
	kind tab
	// finds reports whether the view has a find.
	finds bool
}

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
			part: nil, ready: (*Model).openArtists, reopen: (*Model).openArtists,
			viewKey: func(m *Model, key string) (tea.Cmd, bool) { return m.view.artists.Key(key) },
			key:     nil, sourceKey: (*Model).activeSourceKey, sorts: nil, sortNames: nil, sortChosen: nil,
			row:  func(vw *view) (tuiview.Row, bool) { return artistsRow(vw.artists) },
			draw: drawArtistsTab, title: artists.Title, icon: style.IconArtists, find: media.KindArtists,
			count: kindArtists, kind: tabArtists, finds: true,
		},
		{
			part: nil, ready: nil, reopen: nil, viewKey: (*Model).albumsViewKey, key: albumsTabKey,
			sourceKey:  (*Model).activeSourceKey,
			sorts:      func(m *Model) bool { return m.view.detail == nil },
			sortNames:  func(m *Model) []string { return albumNames(m.view.albums) },
			sortChosen: (*Model).albumSortChosen,
			row:        albumsActionRow, draw: drawAlbumsTab, title: albumsview.Title, icon: style.IconAlbums,
			find: media.KindAlbums, count: kindAlbums, kind: tabAlbums, finds: true,
		},
		{
			part: nil, ready: (*Model).openTracks, reopen: (*Model).openTracks, viewKey: nil,
			key:        func(m *Model, key string) tea.Cmd { return m.trackKey(key) },
			sourceKey:  (*Model).activeSourceKey,
			sorts:      func(m *Model) bool { return m.view.sort.liked },
			sortNames:  func(m *Model) []string { return m.view.sort.trackNames() },
			sortChosen: (*Model).trackSortChosen,
			row:        tracksActionRow, draw: drawTracksTab, title: tracks.Title, icon: style.IconTracks,
			find: media.KindTracks, count: kindTracks, kind: tabTracks, finds: true,
		},
		{
			part: nil, ready: func(m *Model) tea.Cmd { return m.view.lists.Open() },
			reopen:  nil,
			viewKey: (*Model).playlistsViewKey,
			key: func(m *Model, key string) tea.Cmd {
				cmd, _ := m.view.lists.Key(key)

				return cmd
			},
			sourceKey: (*Model).playlistSourceKey, sorts: nil, sortNames: nil, sortChosen: nil,
			row:  func(vw *view) (tuiview.Row, bool) { return listsRow(vw.lists) },
			draw: drawPlaylistsTab, title: playlistsview.Title, icon: style.IconPlaylists,
			find: media.KindPlaylists, count: kindPlaylists, kind: tabPlaylists, finds: true,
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
			part: nil, ready: nil, reopen: nil, viewKey: nil, key: nil, sourceKey: nil,
			sorts: nil, sortNames: nil, sortChosen: nil,
			row: nil, draw: nil, title: queueTitle, icon: style.IconQueue, find: media.KindAll,
			count: kindAlbums, kind: tabQueue, finds: false,
		},
		{
			part: nil, ready: func(m *Model) tea.Cmd { return m.view.radio.Open() },
			reopen:  nil,
			viewKey: (*Model).radioKey, key: nil, sourceKey: nil,
			sorts: nil, sortNames: nil, sortChosen: nil, row: radioActionRow,
			draw: drawRadioTab, title: radio.Title, icon: style.IconRadio, find: media.KindAll,
			count: kindAlbums, kind: tabRadio, finds: false,
		},
		{
			part: nil, ready: func(m *Model) tea.Cmd { return m.view.sources.Open() },
			reopen:  nil,
			viewKey: func(m *Model, key string) (tea.Cmd, bool) { return m.view.sources.Key(key) },
			key:     nil, sourceKey: nil, sorts: nil, sortNames: nil, sortChosen: nil, row: nil,
			draw: func(cv *canvas.Canvas, area *layout.Rect, _ *playback.State, vw *view, pal *style.Palette) {
				drawSourcesTab(cv, area, vw, pal)
			},
			// The sidebar heads its sources with the Sources view, so it shows no icon.
			title: sourcesTitle, icon: "", find: media.KindAll, count: kindAlbums, kind: tabSources,
			finds: false,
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

// albumsTabKey takes the Albums tab's keys the global keys leave: the album detail's while it
// shows, the list's or the grid's otherwise.
//
// Parameters:
//   - model: the model.
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
func albumsTabKey(model *Model, key string) tea.Cmd {
	if model.view.detail != nil {
		cmd, _ := model.view.detail.Key(key)

		return cmd
	}

	return model.albumsKey(key)
}

// tracksActionRow returns the track under the Tracks view's cursor.
//
// Parameters:
//   - vw: the TUI state.
//
// Returns:
//   - tuiview.Row: the row.
//   - bool: whether the cursor is on a track.
func tracksActionRow(vw *view) (tuiview.Row, bool) {
	row := tuiview.RowOf(favorites.KindTrack)
	track, ok := vw.tracks.Focused()

	row.Track = track

	return row, ok
}

// radioActionRow returns the station under the Radio view's cursor, unless Browse shows.
//
// Parameters:
//   - vw: the TUI state.
//
// Returns:
//   - tuiview.Row: the row.
//   - bool: whether the cursor is on a station the keys act on.
func radioActionRow(vw *view) (tuiview.Row, bool) {
	listed, ok := vw.radio.Focused()
	if vw.browse.Showing() || !ok {
		return tuiview.Row{}, false
	}

	row := tuiview.RowOf(favorites.KindStation)

	row.Station = &stations.Station{
		Added: time.Time{}, Name: listed.Name, URL: listed.URL, Genre: listed.Genre, Codec: listed.Codec,
		Country: listed.Country, Description: "", Homepage: "", UUID: "", ID: listed.ID, Kbps: listed.Kbps,
		Variable: listed.Variable,
	}

	return row, true
}
