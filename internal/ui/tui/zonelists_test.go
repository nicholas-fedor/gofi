// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
)

// TestListPoint covers moving a cursor to a clicked row: the rows that show stay where they are,
// and a row out of view scrolls into it.
func TestListPoint(t *testing.T) {
	t.Parallel()

	pos := list{cursor: 12, offset: 0}
	pos.point(5, 10, 30)
	assert.Equal(t, list{cursor: 5, offset: 3}, pos, "the rows the cursor kept in view stay")

	pos.point(20, 10, 30)
	assert.Equal(t, list{cursor: 20, offset: 11}, pos)

	pos.point(20, 25, 30)
	assert.Equal(t, list{cursor: 20, offset: 5}, pos, "no blank rows show below the last row")
}

// TestGridCardZones covers the cards of the Albums grid at both layouts: a click selects a card,
// a double-click opens its album, and the wheel moves a card row.
func TestGridCardZones(t *testing.T) {
	t.Parallel()

	for _, size := range [][2]int{{120, 36}, {80, 24}} {
		r := newMouseRig(t, size[0], size[1])
		r.clickText(t, "▦ Grid", 0)

		col, row := r.cellOf(t, "Moon Safari", 0)
		r.click(t, col, row-albumCardTitleRow+1)
		assert.Equal(t, 2, r.m.view.shelf.albumList.cursor, "a click on the art selects, %dx%d", size[0], size[1])

		r.wheel(t, col, row, tea.MouseWheelDown)
		assert.Equal(t, 2+r.m.view.shelf.grid.size.cols, r.m.view.shelf.albumList.cursor, "the wheel moves a card row")

		col, row = r.cellOfTag(t, gridCardZone{index: r.m.view.shelf.albumList.cursor})
		r.wheel(t, col, row, tea.MouseWheelUp)
		assert.Equal(t, 2, r.m.view.shelf.albumList.cursor)

		col, row = r.cellOf(t, "Dummy", 0)
		r.doubleClick(t, col, row)
		require.NotNil(t, r.m.view.shelf.detail)
		assert.Equal(t, "Dummy", r.m.view.shelf.detail.album.Title)
	}
}

// TestDetailRowZones covers the tracks of the album detail: a click selects a track, the wheel
// moves the cursor, and a double-click plays the album from the track.
func TestDetailRowZones(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	col, row := r.cellOf(t, "Mezzanine", 0)

	r.doubleClick(t, col, row)
	require.NotNil(t, r.m.view.shelf.detail)

	r.clickText(t, "Teardrop", 0)
	assert.Equal(t, 2, r.m.view.shelf.detail.pos.cursor)

	col, row = r.cellOf(t, "Teardrop", 0)
	r.wheel(t, col, row, tea.MouseWheelDown)
	assert.Equal(t, 3, r.m.view.shelf.detail.pos.cursor)

	r.ctrl.EXPECT().Play(mock.Anything, mock.AnythingOfType("[]playback.Item"), 1).Return(nil).Once()

	col, row = r.cellOf(t, "Risingson", 0)
	r.doubleClick(t, col, row)
	assert.Equal(t, 1, r.m.view.shelf.detail.pos.cursor)
}

// TestTrackRowZones covers the rows of the Tracks view: a click selects a track, the wheel moves
// the cursor, and a double-click plays from the track.
func TestTrackRowZones(t *testing.T) {
	t.Parallel()

	r := rigOver(t, 120, 36, &fakeTracks{
		Browser: listingBrowser(local.Name, 30, 30), err: nil, listing: boardTracks(), queries: nil,
		total: boardTrackTotal,
	}, nil)

	r.clickText(t, "♪ Tracks", 0)
	r.clickText(t, "Reckoner", 0)
	assert.Equal(t, 4, r.m.view.tracks.pos.cursor)

	col, row := r.cellOf(t, "Reckoner", 0)
	r.wheel(t, col, row, tea.MouseWheelUp)
	assert.Equal(t, 3, r.m.view.tracks.pos.cursor)

	r.ctrl.EXPECT().Play(mock.Anything, mock.MatchedBy(func(items []playback.Item) bool {
		return len(items) > 0 && items[0].Title == "Glory Box"
	}), 0).Return(nil).Once()

	col, row = r.cellOf(t, "Glory Box", 0)
	r.doubleClick(t, col, row)
}

// TestArtistsRowZones covers the columns of the Artists view: a click on an artist selects it
// and lists its albums, a click on an album moves the focus there and lists its tracks, the
// wheel moves the cursor of the column under it, and a double-click on a track plays the album
// from it.
func TestArtistsRowZones(t *testing.T) {
	t.Parallel()

	r := rigOver(t, 120, 36, artistsBoardBrowser(), nil)
	artists := r.m.view.artists

	r.clickText(t, "♫ Artists", 0)
	r.clickText(t, "Massive Attack", 0)
	assert.Equal(t, artistsBoardArtistRow, artists.artistList.cursor)
	assert.Equal(t, artistsPaneArtists, artists.focus)

	r.clickText(t, "Mezzanine", 0)
	assert.Equal(t, artistsBoardAlbumRow, artists.albumList.cursor)
	assert.Equal(t, artistsPaneAlbums, artists.focus)

	col, row := r.cellOf(t, "Air", 0)
	r.wheel(t, col, row, tea.MouseWheelDown)
	assert.Equal(t, artistsPaneArtists, artists.focus, "the wheel moves the focus to its column")
	assert.Equal(t, artistsBoardArtistRow+1, artists.artistList.cursor)

	col, row = r.cellOf(t, "Massive Attack", 0)
	r.click(t, col, row)
	r.clickText(t, "Mezzanine", 0)

	r.ctrl.EXPECT().Play(mock.Anything, mock.AnythingOfType("[]playback.Item"), 2).Return(nil).Once()

	col, row = r.cellOf(t, "Teardrop", 0)
	r.doubleClick(t, col, row)
	assert.Equal(t, artistsPaneTracks, artists.focus)
}
