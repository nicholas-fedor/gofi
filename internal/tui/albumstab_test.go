// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	albumsview "github.com/nicholas-fedor/gofi/internal/tui/panel/albums"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// TestAlbumsSourceSet covers the lineup as the Albums view lists under it: its generation, a
// new one, the status an outcome gives a source, and a source's album count.
func TestAlbumsSourceSet(t *testing.T) {
	t.Parallel()

	m, _ := browsingModel(t, listingBrowser(source.LocalKey, 3, 3))
	set := m.lineup.ForTab(sourcelist.CountAlbums, nil, "")

	_, gen := set.Generation()
	set.Bump()

	_, after := set.Generation()
	assert.Equal(t, gen+1, after)

	set.Report(after, source.LocalKey, nil)
	set.Tallied(source.LocalKey, 3)

	src, ok := m.lineup.Active()
	require.True(t, ok)
	assert.Equal(t, source.StatusConnected, src.Status)

	count, counted := m.follower.Total(source.LocalKey)
	assert.True(t, counted)
	assert.Equal(t, 3, count)
}

// TestDrawAlbumGridSourceMenu covers the source menu hanging over the grid while it is open, as
// it does over the list.
func TestDrawAlbumGridSourceMenu(t *testing.T) {
	t.Parallel()

	vw := designView(t, "albums-120x36-source-menu.txt")
	cmd, ok := vw.albums.Key(keymap.ViewToggle, "")
	require.True(t, ok)
	settleAlbums(t, vw.albums, cmd)

	st := designtest.HistoryState()
	plain := render(layout.FullMinWidth, 36, &st, &vw, designtest.Palette(t)).Plain()

	for _, entry := range designMenu() {
		assert.Contains(t, plain, entry.Name)
	}
}

// detailShows reports whether the Albums view shows its album detail, whose rows are tracks.
func detailShows(vw *view) bool {
	row, _ := vw.albums.Focused()

	return row.Kind == favorites.KindTrack
}

// openedTitle returns the title of the album the Albums view's detail shows, the last part of
// the view's breadcrumb.
func openedTitle(vw *view) string {
	crumbs := vw.albums.Crumbs()

	return crumbs[len(crumbs)-1]
}

// detailTrack returns the track under the album detail's cursor.
func detailTrack(vw *view) catalog.Track {
	row, _ := vw.albums.Focused()

	return row.Track
}

// detailBoardState returns the Albums view with the album detail as the album detail board shows
// it: the album's tracks loaded and the cursor on Man Next Door.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *albumsview.State: the view.
func detailBoardState(t *testing.T) *albumsview.State {
	t.Helper()

	album := library.DetailAlbum()
	s := loadedAlbumDetail(t, &album, library.DetailTracks(), library.DetailPanel().Height)

	_, ok := s.Click(detail.RowZone{Index: library.DetailCursor})
	require.True(t, ok)

	return s
}

// loadedAlbumDetail returns the Albums view of an album's source with the album's detail open and
// its tracks landed, in a panel of a height, with the cursor on the first track.
//
// Parameters:
//   - t: the test.
//   - album: the album.
//   - tracks: its tracks.
//   - height: the panel's height, including its border.
//
// Returns:
//   - *albumsview.State: the view.
func loadedAlbumDetail(t *testing.T, album *catalog.Album, tracks []catalog.Track, height int) *albumsview.State {
	t.Helper()

	files := &library.AlbumsBrowser{Tracks: tracks}
	s := newBoardAlbums(t, &source.Connection{Browser: files, Key: album.Source, Name: localName}, layout.FullMinWidth, 36)

	s.Resize(layout.Rect{Col: 0, Row: 0, Width: layout.FullMinWidth - layout.SidebarWidth, Height: height})
	opened, ok := s.Update(panelview.OpenAlbumMsg{Album: *album})
	require.True(t, ok)
	settleAlbums(t, s, opened)

	_, ok = s.Focused()
	require.Equal(t, len(tracks) > 0, ok, "the tracks have landed")

	return s
}

// splitFrame returns the rows of the model's frame as plain text.
//
// Parameters:
//   - m: the model.
//
// Returns:
//   - []string: the rows.
func splitFrame(m *Model) []string {
	return strings.Split(plainFrame(m), "\n")
}

// TestSourceMenuFrame covers the open menu at 80x24 drawing over the album rows under it and
// leaving the rest of the frame as the closed menu draws it.
func TestSourceMenuFrame(t *testing.T) {
	t.Parallel()

	st := designtest.State()
	vw := designView(t, "albums-80x24-source-menu.txt")
	openRows := strings.Split(render(80, 24, &st, &vw, designtest.Palette(t)).Plain(), "\n")

	_, ok := vw.albums.Key(keymap.Esc, "")
	require.True(t, ok)

	closedRows := strings.Split(render(80, 24, &st, &vw, designtest.Palette(t)).Plain(), "\n")

	for row := range openRows {
		if row >= 3 && row <= 8 {
			assert.NotEqual(t, closedRows[row], openRows[row], "row %d holds the menu", row)

			continue
		}

		assert.Equal(t, closedRows[row], openRows[row], "row %d", row)
	}

	assert.Contains(t, closedRows[5], "Massive Attack                1998")
}
