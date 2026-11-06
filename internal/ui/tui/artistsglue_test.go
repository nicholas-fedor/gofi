// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source/local"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/marks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
	albumsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/albums"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/artists"
)

// TestArtistsMenus covers the source picker of the Artists panel:
//   - a wide panel names it.
//   - a narrow one shows the source alone.
//   - a view that has listed nothing shows none.
func TestArtistsMenus(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	s, _, _ := artistsBoardState(t)

	wideMenus := artistsMenus(&view{artists: s}, layout.FullMinWidth-layout.SidebarWidth, pal)
	require.Len(t, wideMenus, 2)
	assert.Equal(t, "source ", wideMenus[0].Text)
	assert.Equal(t, "Local ▾", wideMenus[1].Text)

	narrow := artistsMenus(&view{artists: s}, layout.CompactMinWidth, pal)
	require.Len(t, narrow, 1)
	assert.Equal(t, "Local ▾", narrow[0].Text)

	fresh, _, _ := newGlueArtists(t, artists.Rows(listRows(36)), designtest.ArtistsBoard())
	assert.Empty(t, artistsMenus(&view{artists: fresh}, layout.CompactMinWidth, pal))
}

// TestDrawArtistsTab covers the Artists panel reproducing the main panel of the Artists board cell
// for cell, with the source picker in its top border. The source menu shows over it while it is
// open, with the picker marked for a click.
func TestDrawArtistsTab(t *testing.T) {
	t.Parallel()

	area := layout.Rect{Col: layout.SidebarWidth, Row: fullTop, Width: layout.FullMinWidth - layout.SidebarWidth, Height: panelHeight(36)}
	want := designtest.Region(t, "artists-120x36.txt", &area)
	vw := designView(t, "artists-120x36")
	item := playback.ItemOf(designtest.MezzanineTracks()[5])
	st := playback.State{Queue: []playback.Entry{{ID: 1, Item: item}}, Current: 1, Status: playback.StatusPlaying}
	pal := designtest.Palette(t)
	panel := layout.Rect{Col: 0, Row: 0, Width: area.Width, Height: area.Height}

	cv := canvas.New(area.Width, area.Height, pal.Base)
	drawArtistsTab(cv, &panel, &st, &vw, pal)

	rows := strings.Split(cv.Plain(), "\n")
	require.Len(t, rows, len(want))

	for i, row := range rows {
		assert.Equal(t, want[i], row, "board row %d", fullTop+i)
	}

	assert.True(t, slices.ContainsFunc(cv.Zones(), func(zone canvas.Zone) bool { return zone.Tag == sourcePickerZone{} }),
		"the picker takes clicks")

	vw.menu = sourceMenu{entries: designMenu(), cursor: 0, open: true}
	cv = canvas.New(area.Width, area.Height, pal.Base)
	drawArtistsTab(cv, &panel, &st, &vw, pal)
	assert.Contains(t, cv.Plain(), "Jellyfin", "the source menu shows over the panel")
}

// TestArtistsFavoriteKeys covers the keys the Artists view asks the favorites about: its artists,
// the picked artist's albums and the picked album's tracks. It also covers the marks reading each
// kind's key.
func TestArtistsFavoriteKeys(t *testing.T) {
	t.Parallel()

	s, _, _ := artistsBoardState(t)
	keys := artistsFavoriteKeys(nil, s)

	listed := slices.Collect(s.Artists())
	albums := slices.Collect(s.Albums())
	tracks := slices.Collect(s.Tracks())
	require.Len(t, keys, len(listed)+len(albums)+len(tracks))

	favs := marks.New()
	favs.Set(favorites.ArtistKey(&listed[0]), true)
	favs.Set(favorites.AlbumKey(&albums[1]), true)
	favs.Set(favorites.TrackKey(tracks[2].Source, tracks[2].Ref), true)

	assert.True(t, favs.Artist(&listed[0]))
	assert.False(t, favs.Artist(&listed[1]))
	assert.True(t, favs.Album(&albums[1]))
	assert.False(t, favs.Album(&albums[0]))
	assert.True(t, favs.Track(&tracks[2]))
	assert.False(t, favs.Track(&tracks[0]))
}

// TestArtistsRow covers the row the keys act on in the Artists view: the album under the cursor
// of the Albums column, the artist of the Artists column, and the track of the Tracks column,
// each of its kind.
func TestArtistsRow(t *testing.T) {
	t.Parallel()

	s, _, _ := artistsBoardState(t)

	row, ok := artistsRow(s)
	require.True(t, ok)
	assert.Equal(t, favorites.KindAlbum, row.Kind)
	assert.Equal(t, "Mezzanine", row.Album.Title)

	settleGlueArtists(t, s, keyOf(t, s, keymap.Left))
	row, ok = artistsRow(s)
	require.True(t, ok)
	assert.Equal(t, favorites.KindArtist, row.Kind)
	assert.Equal(t, "Massive Attack", row.Artist.Name)

	settleGlueArtists(t, s, keyOf(t, s, keymap.Right))
	settleGlueArtists(t, s, keyOf(t, s, keymap.Right))
	row, ok = artistsRow(s)
	require.True(t, ok)
	assert.Equal(t, favorites.KindTrack, row.Kind)
	assert.Equal(t, "Angel", row.Track.Title)

	fresh, _, _ := newGlueArtists(t, artists.Rows(listRows(36)), designtest.ArtistsBoard())
	_, ok = artistsRow(fresh)
	assert.False(t, ok, "no row has loaded")
}

// TestArtistsAlbumOrder covers the model's Artists view listing one artist's albums in the Albums
// tab's order for them, as the active source offers it. The local files keep no play counts, so
// most played lists as the most recently added.
func TestArtistsAlbumOrder(t *testing.T) {
	t.Parallel()

	files := designtest.ArtistsBoard()
	m, _ := tabsModel(t, layout.FullMinWidth, 36, files)

	m.lineup.list[0].Sorts = local.AlbumSorts()
	m.view.albums.Show()

	// artistOrder chooses the order of one artist's albums on the Albums tab.
	artistOrder := func(order media.AlbumSort) {
		m.view.albums.Filter(albumsview.Artist{Ref: "ar-1", Name: "ar-1"})
		m.view.albums.SortBy(order)
		m.view.albums.Filter(albumsview.Artist{Ref: "", Name: ""})
	}

	artistOrder(media.SortName)
	pressAndLoad(t, m, keyRune('1'))
	pressAndLoad(t, m, keyCode(tea.KeyDown))
	require.NotEmpty(t, files.AlbumQueries)
	assert.Equal(t, media.SortName, files.AlbumQueries[len(files.AlbumQueries)-1].Sort)

	// A new order starts a new generation, which lists the artists again.
	artistOrder(media.SortPlays)
	drain(t, m, m.openArtists())
	pressAndLoad(t, m, keyCode(tea.KeyDown))
	assert.Equal(t, media.SortAdded, files.AlbumQueries[len(files.AlbumQueries)-1].Sort,
		"the local files keep no play counts")
}

// TestArtistsInModel covers the Artists view in the model:
//   - 1 opens it on the active source's artists.
//   - the arrows move between its columns rather than seek.
//   - enter on a track plays its album from it.
//   - ], ctrl+r and a source menu choice list the new generation from the top.
func TestArtistsInModel(t *testing.T) {
	t.Parallel()

	files, server := designtest.ArtistsBoard(), designtest.ArtistsBoard()
	m, ctrl := tabsModel(t, layout.FullMinWidth, 36, files, server)

	pressAndLoad(t, m, keyRune('1'))
	require.Equal(t, tabArtists, m.view.tab)

	assert.Len(t, slices.Collect(m.view.artists.Artists()), paging.DefaultPageSize)
	assert.Contains(t, plainFrame(m), "╭─ Artists 336")

	// The mock expects no seek, so an arrow that seeks fails the test.
	pressAndLoad(t, m, keyCode(tea.KeyLeft))

	for range designtest.ArtistsArtistRow {
		pressAndLoad(t, m, keyCode(tea.KeyDown))
	}

	assert.Equal(t, []string{titleOf(tabArtists), "Massive Attack"}, crumbsOf(&m.view))

	for _, key := range []tea.KeyPressMsg{keyCode(tea.KeyRight), keyRune('j'), keyRune('j'), keyCode(tea.KeyRight)} {
		pressAndLoad(t, m, key)
	}

	require.Equal(t, artists.PaneTracks, m.view.artists.Focus())

	ctrl.EXPECT().Play(mock.Anything, playback.QueueOf(designtest.MezzanineTracks()), 1).Return(nil).Once()

	pressAndLoad(t, m, keyRune('j'))
	pressAndLoad(t, m, keyCode(tea.KeyEnter))

	// steps lists each source key with the source the view lists after it and its browser.
	steps := []struct {
		browser *designtest.ArtistsBrowser
		keys    []tea.KeyPressMsg
		name    string
	}{
		{keys: []tea.KeyPressMsg{keyRune(']')}, name: "server 1", browser: server},
		{keys: []tea.KeyPressMsg{ctrlKey('r')}, name: "server 1", browser: server},
		{keys: []tea.KeyPressMsg{ctrlKey('s'), keyRune('k'), keyCode(tea.KeyEnter)}, name: localName, browser: files},
	}

	for _, step := range steps {
		_, before := m.lineup.generation()
		asked := len(step.browser.ArtistQueries)

		for _, key := range step.keys {
			pressAndLoad(t, m, key)
		}

		_, gen := m.lineup.generation()

		assert.Greater(t, gen, before, "the key starts a new generation")
		assert.Greater(t, len(step.browser.ArtistQueries), asked, "the view lists the new generation")
		assert.Equal(t, step.name, m.view.artists.Source())
		assert.Equal(t, artists.PaneArtists, m.view.artists.Focus(), "the view starts from the top")
		assert.Equal(t, 0, m.view.artists.Cursor(artists.PaneArtists), "the view starts from the top")
		assert.Len(t, slices.Collect(m.view.artists.Artists()), paging.DefaultPageSize)
	}
}

// TestArtistsRowZones covers the columns of the Artists view:
//   - a click on an artist selects it and lists its albums.
//   - a click on an album moves the focus there and lists its tracks.
//   - the wheel moves the cursor of the column under it.
//   - a double-click on a track plays the album from it.
func TestArtistsRowZones(t *testing.T) {
	t.Parallel()

	r := rigOver(t, 120, 36, designtest.ArtistsBoard(), nil)
	view := r.m.view.artists

	r.clickText(t, "♫ Artists", 0)
	r.clickText(t, "Massive Attack", 0)
	assert.Equal(t, designtest.ArtistsArtistRow, view.Cursor(artists.PaneArtists))
	assert.Equal(t, artists.PaneArtists, view.Focus())

	r.clickText(t, "Mezzanine", 0)
	assert.Equal(t, designtest.ArtistsAlbumRow, view.Cursor(artists.PaneAlbums))
	assert.Equal(t, artists.PaneAlbums, view.Focus())

	col, row := r.cellOf(t, "Air", 0)
	r.wheel(t, col, row, tea.MouseWheelDown)
	assert.Equal(t, artists.PaneArtists, view.Focus(), "the wheel moves the focus to its column")
	assert.Equal(t, designtest.ArtistsArtistRow+1, view.Cursor(artists.PaneArtists))

	col, row = r.cellOf(t, "Massive Attack", 0)
	r.click(t, col, row)
	r.clickText(t, "Mezzanine", 0)

	r.ctrl.EXPECT().Play(mock.Anything, mock.AnythingOfType("[]playback.Item"), 2).Return(nil).Once()

	col, row = r.cellOf(t, "Teardrop", 0)
	r.doubleClick(t, col, row)
	assert.Equal(t, artists.PaneTracks, view.Focus())
}

// TestArtistsAddEnded covers the toast of an artist's add that stopped partway: an info toast for
// one the user stopped, an error toast that says how far a failed one got, and one with the log's
// body alone when no album was added. Another message is left to the other parts.
func TestArtistsAddEnded(t *testing.T) {
	t.Parallel()

	tests := []struct {
		ended artists.AddEndedMsg
		want  toast.Item
	}{
		{
			artists.AddEndedMsg{Err: nil, Artist: "Massive Attack", Added: 2, Albums: 5},
			toast.Item{Title: "Stopped adding Massive Attack", Body: "2 of 5 albums added", Kind: toast.Info},
		},
		{
			artists.AddEndedMsg{Err: errEditor, Artist: "Massive Attack", Added: 2, Albums: 5},
			toast.Item{
				Title: "Could not add Massive Attack", Body: "2 of 5 albums added · Details in gofi.log", Kind: toast.Error,
			},
		},
		{
			artists.AddEndedMsg{Err: errEditor, Artist: "Massive Attack", Added: 0, Albums: 0},
			toast.Item{Title: "Could not add Massive Attack", Body: "Details in gofi.log", Kind: toast.Error},
		},
	}

	for _, tt := range tests {
		m, _ := newTestModel(t, "dark")

		_, ok := m.artistsMsg(tt.ended)
		require.True(t, ok)

		shown := m.view.toasts.Shown()
		require.Len(t, shown, 1)
		assert.Equal(t, tt.want.Title, shown[0].Title)
		assert.Equal(t, tt.want.Body, shown[0].Body)
		assert.Equal(t, tt.want.Kind, shown[0].Kind)
	}

	m, _ := newTestModel(t, "dark")

	_, ok := m.artistsMsg(tracksMsg{loadErr: nil, playErr: nil, key: "", gen: 0, playlist: false})
	assert.False(t, ok)
}
