// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artists

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// TestClick covers a click on a row moving the focus to its column and selecting it. The next
// column then lists the row's albums or tracks. A click on a zone that is not the view's is left
// to the caller.
func TestClick(t *testing.T) {
	t.Parallel()

	s, _, _ := artistsBoardState(t)

	cmd, ok := s.Click(rowZone{Pane: paneArtists, Index: 0})
	require.True(t, ok)
	settleArtists(t, s, cmd)
	assert.Equal(t, paneArtists, s.focus)
	assert.Equal(t, 0, s.artists.Cursor())
	assert.Equal(t, "artist-0", s.artist.ref)

	cmd, ok = s.Click(rowZone{Pane: paneTracks, Index: 3})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, paneTracks, s.focus)

	cmd, ok = s.Click(struct{}{})
	assert.False(t, ok)
	assert.Nil(t, cmd)
	assert.Nil(t, s.point(pane(9), 0), "a column the view does not have picks nothing")
}

// TestContext covers a right click on a row selecting it and giving its title and its column's
// entries. Those are the track entries on a track, the play entries on an album, and Open and Add
// to queue on an artist.
//
// A zone that is not the view's has no menu.
func TestContext(t *testing.T) {
	t.Parallel()

	s, _, _ := artistsBoardState(t)

	own, cmd, ok := s.Context(rowZone{Pane: paneTracks, Index: 2})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, paneTracks, s.focus)
	assert.Equal(t, view.TrackEntries(), own.Entries)
	assert.Equal(t, "Teardrop", own.Title)

	own, cmd, ok = s.Context(rowZone{Pane: paneAlbums, Index: 1})
	require.True(t, ok)
	settleArtists(t, s, cmd)
	assert.Equal(t, paneAlbums, s.focus)
	assert.Equal(t, view.ContextMenu{Title: "Protection", Entries: view.PlayEntries()}, own)

	own, cmd, ok = s.Context(rowZone{Pane: paneArtists, Index: 0})
	require.True(t, ok)
	settleArtists(t, s, cmd)
	assert.Equal(t, paneArtists, s.focus)
	assert.Equal(t, "artist-0", s.artist.ref)
	assert.Equal(t, view.ContextMenu{Title: "Air", Entries: []menu.ContextItem{
		{Ask: nil, Label: caption.OpenLabel, Key: keymap.Enter},
		{Ask: nil, Label: caption.AddToQueueLabel, Key: keymap.Add},
	}}, own)

	own, cmd, ok = s.Context(struct{}{})
	assert.False(t, ok)
	assert.Zero(t, own)
	assert.Nil(t, cmd)
}

// TestDoubleClick covers a double-click on a track playing its album from it, and one on a zone
// that is not the view's left to the caller.
func TestDoubleClick(t *testing.T) {
	t.Parallel()

	s, ctrl, _ := artistsBoardState(t)

	ctrl.EXPECT().Play(mock.Anything, mock.AnythingOfType("[]queue.Item"), 2).Return(nil).Once()

	cmd, ok := s.DoubleClick(rowZone{Pane: paneTracks, Index: 2})
	require.True(t, ok)
	assert.Empty(t, settleArtists(t, s, cmd))
	assert.Equal(t, paneTracks, s.focus)

	_, ok = s.DoubleClick(struct{}{})
	assert.False(t, ok)
}

// TestScroll covers the wheel over a row scrolling its column 3 rows and leaving the column's
// cursor and the focus where they are, and the wheel over a zone that is not the view's left to
// the caller.
func TestScroll(t *testing.T) {
	t.Parallel()

	s, _, _ := artistsBoardState(t)
	focus, top := s.focus, s.artists.Visible(s.rows).Offset

	cmd, ok := s.Scroll(rowZone{Pane: paneArtists, Index: 0}, keymap.Down)
	require.True(t, ok)
	settleArtists(t, s, cmd)
	assert.Equal(t, focus, s.focus)
	assert.Equal(t, library.ArtistsArtistRow, s.artists.Cursor())
	assert.Equal(t, top+3, s.artists.Visible(s.rows).Offset)

	_, ok = s.Scroll(struct{}{}, keymap.Up)
	assert.False(t, ok)
}

// TestScrollTo covers each column showing the window its scrollbar scrolls to, kept within the
// column's rows, with the column's cursor and the focus left where they are. Another list's
// scrollbar is left to the caller.
func TestScrollTo(t *testing.T) {
	t.Parallel()

	s, _, _ := artistsBoardState(t)
	focus, artist, album, track := s.focus, s.artists.Cursor(), s.albums.Cursor(), s.trackList.Cursor

	cmd, ok := s.ScrollTo(scrollbar.To{ID: columnBar{Pane: paneArtists}, First: 10, Visible: s.rows})
	require.True(t, ok)
	settleArtists(t, s, cmd)
	assert.Equal(t, 10, s.artists.Visible(s.rows).Offset)

	for _, pane := range []pane{paneAlbums, paneTracks} {
		_, ok = s.ScrollTo(scrollbar.To{ID: columnBar{Pane: pane}, First: 10, Visible: s.rows})
		assert.True(t, ok)
		assert.Zero(t, s.visible(pane, s.rows).Offset, "the rows fit, so the window stays at the top")
	}

	_, ok = s.ScrollTo(scrollbar.To{ID: "another list", First: 0, Visible: s.rows})
	assert.False(t, ok)

	assert.Equal(t, focus, s.focus)
	assert.Equal(t, artist, s.artists.Cursor())
	assert.Equal(t, album, s.albums.Cursor())
	assert.Equal(t, track, s.trackList.Cursor)
}

// TestScrollSideways covers a sideways step of the wheel over a row, which moves the focus a column
// from the column under the pointer, and elsewhere, where it does nothing.
func TestScrollSideways(t *testing.T) {
	t.Parallel()

	s, _, _ := artistsBoardState(t)

	_, ok := s.ScrollSideways(rowZone{Pane: paneArtists, Index: 0}, keymap.Right)
	require.True(t, ok)
	assert.Equal(t, paneAlbums, s.focus)

	s.ScrollSideways(rowZone{Pane: paneAlbums, Index: 0}, keymap.Right)
	assert.Equal(t, paneTracks, s.focus)

	s.ScrollSideways(rowZone{Pane: paneAlbums, Index: 0}, keymap.Left)
	assert.Equal(t, paneArtists, s.focus, "the step starts from the column under the pointer")

	_, ok = s.ScrollSideways(view.BackgroundZone{}, keymap.Right)
	assert.False(t, ok)
}

// TestMarkColumn covers each loaded row of a column taking its zone, and the note of a column still
// loading taking none.
func TestMarkColumn(t *testing.T) {
	t.Parallel()

	s, _, _ := artistsBoardState(t)
	st := playback.State{}
	cv := artistsCanvas(t, s, &st)
	zones := cv.Zones()

	zone, ok := zones.At(1, 3)
	require.True(t, ok)
	assert.Equal(t, rowZone{Pane: paneArtists, Index: 0}, zone.Tag)

	zone, ok = zones.At(30, 3+library.ArtistsAlbumRow)
	require.True(t, ok)
	assert.Equal(t, rowZone{Pane: paneAlbums, Index: library.ArtistsAlbumRow}, zone.Tag)

	s.tracksDone = false
	cv = artistsCanvas(t, s, &st)

	_, ok = cv.Zones().At(70, 1+table.HeaderRows)
	assert.False(t, ok, "the loading note takes no zone")
}

// TestArtistsSourceMenu covers the Artists view's source menu.
//
// ctrl+s and a click on the source picker open it, and it shows under the picker. While it shows,
// it takes the keys and the clicks, and the wheel elsewhere does nothing. Picking a source sends
// the TUI a request to make it active, and a panel with no room or the view opening again closes
// the menu.
func TestArtistsSourceMenu(t *testing.T) {
	t.Parallel()

	s, _ := newArtistsTest(t, boardRows, library.ArtistsBoard(), library.ArtistsBoard())
	settleArtists(t, s, openActive(s))

	picker, marked := designtest.ZoneAt(t, artistsCanvas(t, s, &playback.State{}), "Local ▾")
	require.True(t, marked, "the source picker takes clicks")

	_, took := s.Click(picker)
	require.True(t, took)
	require.True(t, s.Menu())
	assert.Contains(t, artistsCanvas(t, s, &playback.State{}).Plain(), "● server 1")

	_, took = s.Scroll(rowZone{Pane: paneArtists, Index: 2}, keymap.Down)
	assert.True(t, took)
	assert.Zero(t, s.artists.Cursor(), "the wheel outside the menu does nothing")

	cmd, took := s.Key(keymap.Down, "")
	require.True(t, took)
	require.Nil(t, cmd)

	cmd, _ = s.Key(keymap.Enter, "")
	require.NotNil(t, cmd)
	assert.Equal(t, view.ActivateSourceMsg{Key: "server:1", Step: 0}, cmd())
	assert.False(t, s.Menu())

	_, _ = s.Key(keymap.SourceMenu, "")
	assert.Nil(t, s.Resize(layout.Rect{}))
	assert.False(t, s.Menu())

	_, _ = s.Key(keymap.SourceMenu, "")
	s.Open()
	assert.False(t, s.Menu())
}

// TestBackground covers a right click on the panel's background giving the Artists view's own menu,
// with Sort…, Source…, Find…, and Refresh.
func TestBackground(t *testing.T) {
	t.Parallel()

	s, _, _ := artistsBoardState(t)

	own, cmd, ok := s.Context(view.BackgroundZone{})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, view.ContextMenu{
		Title:   title,
		Entries: append([]menu.ContextItem{view.SortEntry()}, view.BrowseEntries()...),
		Places:  nil,
	}, own)
}

// TestCursorZone covers the zone the menu key opens a menu at, which is the row under the cursor of
// the column with focus.
func TestCursorZone(t *testing.T) {
	t.Parallel()

	s, _, _ := artistsBoardState(t)

	_, _, ok := s.Context(rowZone{Pane: paneTracks, Index: 2})
	require.True(t, ok)
	assert.Equal(t, rowZone{Pane: paneTracks, Index: 2}, s.CursorZone())
}
