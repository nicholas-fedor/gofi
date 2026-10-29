// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/marks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/albumdetail"
	albumsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/albums"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/detail"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// detailModel builds a 120x36 model over the board's local albums and a server, with the local
// files listing Mezzanine's tracks for any album and its first page loaded.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Model: the model.
//   - *mocks.MockControls: the controller mock, for setting expectations.
//   - *fakeBrowser: the local files' browser.
func detailModel(t *testing.T) (*Model, *mocks.MockControls, *fakeBrowser) {
	t.Helper()

	files := listingBrowser(source.LocalKey, 0, designtest.AlbumsCount)
	files.listing = designtest.BoardAlbums()
	files.tracks = designtest.DetailTracks()

	m, ctrl := browsingModel(t, files, listingBrowser("server:1", 30, 30))
	drain(t, m, send(m, tea.WindowSizeMsg{Width: 120, Height: 36}))

	return m, ctrl, files
}

// TestAlbumDetailInModel covers the album detail in the model:
//   - enter on an album opens it under the breadcrumb Albums › title and loads its tracks.
//   - enter plays from the track under the cursor.
//   - a adds that track and A the whole album.
//   - esc goes back to the album list where it was.
func TestAlbumDetailInModel(t *testing.T) {
	t.Parallel()

	m, ctrl, files := detailModel(t)
	items := playback.QueueOf(designtest.DetailTracks())

	mock.InOrder(
		ctrl.EXPECT().Play(mock.Anything, items, 1).Return(nil).Once(),
		ctrl.EXPECT().Add(mock.Anything, items[1:2]).Return(nil).Once(),
		ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Once(),
	)

	pressAndLoad(t, m, keyRune('j'))
	pressAndLoad(t, m, keyCode(tea.KeyEnter))

	require.NotNil(t, m.view.detail)
	assert.Equal(t, []string{"1"}, files.refs, "the detail loads Dummy, the album under the cursor")

	rows := splitFrame(m)
	assert.Contains(t, rows[0], "gofi › Albums › Dummy")
	assert.Contains(t, rows[fullTop], "╭─ Dummy ─")
	assert.Contains(t, plainFrame(m), "Dissolved Girl")

	for _, key := range []tea.KeyPressMsg{keyRune('j'), keyCode(tea.KeyEnter), keyRune('a'), keyRune('A')} {
		assert.Nil(t, press(t, m, key), key.String())
	}

	pressAndLoad(t, m, keyCode(tea.KeyEscape))
	assert.Nil(t, m.view.detail)
	assert.Equal(t, 1, m.view.albums.Cursor(), "the list keeps its cursor")
	assert.Contains(t, splitFrame(m)[0], "gofi › Albums ")
}

// TestAlbumDetailCloses covers the album detail closing on a tab key, the Albums key included. It
// also closes on a source switch, which drops its late tracks too. The keys of the album list, such
// as the source menu key, wait for it to close.
func TestAlbumDetailCloses(t *testing.T) {
	t.Parallel()

	m, _, _ := detailModel(t)

	open := func() {
		t.Helper()

		drain(t, m, openDetail(t, m))
		require.NotNil(t, m.view.detail)
	}

	open()
	pressAndLoad(t, m, tabPress(tabQueue))
	assert.Nil(t, m.view.detail, "another view closes the detail")

	pressAndLoad(t, m, keyRune('2'))
	open()
	pressAndLoad(t, m, keyRune('2'))
	assert.Nil(t, m.view.detail, "the Albums key goes back to the list")

	open()
	pressAndLoad(t, m, ctrlKey('s'))
	assert.False(t, m.view.menu.open, "the source menu waits for the detail to close")

	_, late := m.Update(keyCode(tea.KeyEnter))
	require.NotNil(t, late)
	drain(t, m, send(m, keyCode(tea.KeyEscape)))

	late = openDetail(t, m)
	pressAndLoad(t, m, keyRune(']'))
	assert.Nil(t, m.view.detail, "a source switch closes the detail")
	assert.Equal(t, "server 1", m.view.albums.Source())

	m.Update(late())
	assert.Nil(t, m.view.detail, "the late tracks open nothing")
}

// TestAlbumDetailRefresh covers ctrl+r while the detail shows: the source's listing and the
// album's tracks load again in a new generation, and an answer from the old one is dropped.
func TestAlbumDetailRefresh(t *testing.T) {
	t.Parallel()

	m, _, files := detailModel(t)

	stale := openDetail(t, m)
	require.NotNil(t, stale)

	_, gen := m.lineup.generation()

	pressAndLoad(t, m, ctrlKey('r'))

	_, after := m.lineup.generation()
	assert.Greater(t, after, gen)
	assert.Equal(t, []string{"0"}, files.refs, "the refresh loads the album again")

	_, loaded := m.view.detail.Focused()
	assert.True(t, loaded)

	files.err = errRefused
	m.Update(stale())

	_, loaded = m.view.detail.Focused()
	assert.True(t, loaded, "the old generation's answer is dropped")
	assert.NotContains(t, plainFrame(m), table.FailedCopy)
}

// TestAlbumDetailReports covers the tracks the detail loads setting the status of their source,
// with a failure marking it offline and showing the failure row.
func TestAlbumDetailReports(t *testing.T) {
	t.Parallel()

	m, _, files := detailModel(t)
	files.err = errRefused

	pressAndLoad(t, m, keyCode(tea.KeyEnter))

	src, ok := m.lineup.active()
	require.True(t, ok)
	assert.Equal(t, source.StatusOffline, src.Status)
	assert.Contains(t, plainFrame(m), style.GlyphFailed+table.FailedCopy)

	m.view.detail = nil
	assert.Nil(t, m.reloadDetail(), "no detail, nothing to reload")
}

// openDetail presses enter on the Albums tab and opens the album detail it asks for, without
// loading the album's tracks.
//
// Parameters:
//   - t: the test.
//   - m: the model.
//
// Returns:
//   - tea.Cmd: the command that loads the tracks.
func openDetail(t *testing.T, m *Model) tea.Cmd {
	t.Helper()

	open := send(m, keyCode(tea.KeyEnter))
	require.NotNil(t, open, "enter asks to open the album detail")

	msg, ok := open().(albumsview.OpenMsg)
	require.True(t, ok)

	return send(m, msg)
}

// detailBoardState returns the album detail as the album detail board shows it: the album's
// tracks loaded and the cursor on Man Next Door.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *albumdetail.State: the detail.
func detailBoardState(t *testing.T) *albumdetail.State {
	t.Helper()

	album := designtest.DetailAlbum()
	s := loadedAlbumDetail(t, &album, designtest.DetailTracks(), designtest.DetailPanel().Height)

	_, ok := s.Click(detail.RowZone{Index: designtest.DetailCursor})
	require.True(t, ok)

	return s
}

// loadedAlbumDetail returns the album detail of an album whose tracks have landed, in a panel of a
// height, with the cursor on the first track.
//
// Parameters:
//   - t: the test.
//   - album: the album.
//   - tracks: its tracks.
//   - height: the panel's height, including its border.
//
// Returns:
//   - *albumdetail.State: the detail.
func loadedAlbumDetail(t *testing.T, album *media.Album, tracks []media.Track, height int) *albumdetail.State {
	t.Helper()

	log := zerolog.Nop()
	files := listingBrowser(album.Source, 0, 0)
	files.tracks = tracks

	s := albumdetail.New(album, albumdetail.Deps{
		Lineup: viewLineup{lineup: newLineup(t.Context(), nil), kind: kindAlbums}, Ctrl: mocks.NewMockControls(t),
		Call: testCall(t), Log: &log,
	})
	s.Resize(height)

	_, ok := s.Update(s.Load(files)())
	require.True(t, ok)

	_, ok = s.Focused()
	require.Equal(t, len(tracks) > 0, ok, "the tracks have landed")

	return s
}

// TestAlbumDetailMarks covers the album detail drawn with the marks: the album's title and each
// favorite track take the favorite's mark.
func TestAlbumDetailMarks(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	panel := designtest.DetailPanel()
	vw := view{tabs: tabSpecs(), detail: detailBoardState(t), marks: marks.New()}
	album := designtest.DetailAlbum()
	track := designtest.DetailTracks()[0]

	vw.marks.Set(favorites.AlbumKey(&album), true)
	vw.marks.Set(favorites.TrackKey(track.Source, track.Ref), true)

	cv := canvas.New(140, 40, pal.Base)
	st := playback.State{}

	drawAlbumDetailTab(cv, &panel, &st, &vw, pal)

	rows := strings.Split(cv.Plain(), "\n")
	assert.Contains(t, rows[panel.Row+2], "Mezzanine "+style.GlyphFavorite)
	assert.Contains(t, rows[panel.Row+13], style.EdgeVertical+style.GlyphFavorite+"  1  Angel")
}

// TestDetailButtons covers the album detail's buttons:
//   - Play plays the album from its first track.
//   - Shuffle turns shuffle on and then does the same.
//   - Add to queue adds the album.
//   - the back hint goes back to the album list.
func TestDetailButtons(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	col, row := r.cellOf(t, "Mezzanine", 0)

	r.doubleClick(t, col, row)
	require.NotNil(t, r.m.view.detail)
	r.clickText(t, "Teardrop", 0)

	album := mock.MatchedBy(func(items []playback.Item) bool { return len(items) == len(designtest.DetailTracks()) })

	mock.InOrder(
		r.ctrl.EXPECT().Play(mock.Anything, album, 0).Return(nil).Once(),
		r.ctrl.EXPECT().SetShuffle(mock.Anything, true).Return(nil).Once(),
		r.ctrl.EXPECT().Play(mock.Anything, album, 0).Return(nil).Once(),
		r.ctrl.EXPECT().Add(mock.Anything, album).Return(nil).Once(),
	)

	r.clickText(t, style.GlyphPlay+" Play", 0)
	r.clickText(t, style.GlyphShuffle+" Shuffle", 0)
	r.clickText(t, "+ Add to queue", 0)

	r.clickText(t, detail.BackHint, 0)
	assert.Nil(t, r.m.view.detail)
}

// TestDetailButtonsBeforeTracks covers the buttons while the tracks have not loaded, which do
// nothing.
func TestDetailButtonsBeforeTracks(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	r.local.tracks = nil

	col, row := r.cellOf(t, "Mezzanine", 0)
	r.doubleClick(t, col, row)
	require.NotNil(t, r.m.view.detail)

	for _, button := range []string{style.GlyphPlay + " Play", style.GlyphShuffle + " Shuffle", "+ Add to queue"} {
		col, row = r.cellOf(t, button, 0)
		assert.Nil(t, send(r.m, tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0}), button)
	}
}

// TestDetailRowZones covers the tracks of the album detail. A click selects a track, and the wheel
// moves the cursor. A double-click plays the album from the track.
func TestDetailRowZones(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	col, row := r.cellOf(t, "Mezzanine", 0)

	r.doubleClick(t, col, row)
	require.NotNil(t, r.m.view.detail)

	r.clickText(t, "Teardrop", 0)
	assert.Equal(t, 2, r.m.view.detail.Cursor())

	col, row = r.cellOf(t, "Teardrop", 0)
	r.wheel(t, col, row, tea.MouseWheelDown)
	assert.Equal(t, 3, r.m.view.detail.Cursor())

	r.ctrl.EXPECT().Play(mock.Anything, mock.AnythingOfType("[]playback.Item"), 1).Return(nil).Once()

	col, row = r.cellOf(t, "Risingson", 0)
	r.doubleClick(t, col, row)
	assert.Equal(t, 1, r.m.view.detail.Cursor())
}

// TestAlbumDetailKeys covers the keys of the album detail the marks ask about: the album's own and
// its tracks', and none while no detail shows.
func TestAlbumDetailKeys(t *testing.T) {
	t.Parallel()

	album := designtest.DetailAlbum()
	tracks := designtest.DetailTracks()
	want := make([]favorites.Key, 0, 1+len(tracks))
	want = append(want, favorites.AlbumKey(&album))

	for i := range tracks {
		want = append(want, favorites.TrackKey(tracks[i].Source, tracks[i].Ref))
	}

	assert.Equal(t, want, albumDetailKeys(nil, detailBoardState(t)))
	assert.Nil(t, albumDetailKeys(nil, nil))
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
