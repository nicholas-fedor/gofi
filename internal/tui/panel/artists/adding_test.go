// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artists

import (
	"strconv"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
	viewmocks "github.com/nicholas-fedor/gofi/internal/tui/panel/mocks"
)

// boardAlbums is how many albums Massive Attack has on the Artists board.
const boardAlbums = 5

// addingTest returns the Artists board's view with the Artists column in focus on Massive Attack,
// whose five albums each hold one track of their own.
//
// Returns:
//   - *State: the view.
//   - *viewmocks.MockPlayer: the controller mock.
//   - *library.ArtistsBrowser: the local files' browser.
func addingTest(t *testing.T) (*State, *viewmocks.MockPlayer, *library.ArtistsBrowser) {
	t.Helper()

	s, ctrl, files := artistsBoardState(t)
	s.focus = PaneArtists

	for i := range boardAlbums {
		ref := "album-" + strconv.Itoa(i)
		files.TrackLists[ref] = []catalog.Track{{Source: source.LocalKey, Ref: ref + "/1", Title: ref}}
	}

	return s, ctrl, files
}

// albumItems returns the queue items of a test album's one track.
//
// Parameters:
//   - files: the browser.
//   - album: the album's place among the artist's.
//
// Returns:
//   - []queue.Item: the items.
func albumItems(files *library.ArtistsBrowser, album int) []queue.Item {
	return queue.Of(files.TrackLists["album-"+strconv.Itoa(album)])
}

// pressKey sends one key press to the view, which must take it, and returns what it starts
// without running it.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - tea.Cmd: what the key starts.
func pressKey(t *testing.T, s *State, key string) tea.Cmd {
	t.Helper()

	cmd, ok := s.Key(key, "")
	require.True(t, ok, "the view takes %s", key)

	return cmd
}

// step runs cmd, which must be one command, and returns its message without handing it on.
//
// Parameters:
//   - t: the test.
//   - cmd: the command.
//
// Returns:
//   - tea.Msg: the message.
func step(t *testing.T, cmd tea.Cmd) tea.Msg {
	t.Helper()

	require.NotNil(t, cmd)

	return cmd()
}

// land hands msg to the view, which must take it.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: what the view starts.
func land(t *testing.T, s *State, msg tea.Msg) tea.Cmd {
	t.Helper()

	cmd, ok := s.Update(msg)
	require.True(t, ok)

	return cmd
}

// progress returns the text the panel's top border shows before the source picker, or "" for
// none.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//   - width: the panel's width.
//
// Returns:
//   - string: the progress.
func progress(t *testing.T, s *State, width int) string {
	t.Helper()

	pal := designtest.Palette(t)
	picker := []style.Segment{{Style: pal.Style(theme.TextMuted, theme.Background, false), Text: "source Local ▾"}}
	menus := s.addMenus(&layout.Rect{Col: 0, Row: 0, Width: width, Height: boardRows}, picker, pal)

	if len(menus) == len(picker) {
		return ""
	}

	require.Len(t, menus, len(picker)+2)
	assert.Equal(t, style.Separator, menus[1].Text)
	assert.Equal(t, pal.Style(theme.Accent, theme.Background, true), menus[0].Style, "the progress is in the accent")

	return menus[0].Text
}

// TestArtistAddSteps covers an artist's albums joining the queue one at a time, each once its
// tracks load, in the order the Albums column lists them. The progress names the album being
// added, and clears once the last has joined, with no message of its end.
func TestArtistAddSteps(t *testing.T) {
	t.Parallel()

	s, ctrl, files := addingTest(t)
	listing := step(t, pressKey(t, s, "a"))

	assert.Empty(t, progress(t, s, boardWidth), "no progress before the albums are listed")

	next := land(t, s, listing)

	for album := range boardAlbums {
		want := "◐ adding " + strconv.Itoa(album+1) + " of 5 albums"
		assert.Equal(t, want, progress(t, s, boardWidth))

		ctrl.EXPECT().Add(mock.Anything, albumItems(files, album)).Return(nil).Once()

		next = land(t, s, step(t, next))
	}

	assert.Nil(t, next, "the last album ends the add quietly")
	assert.Empty(t, progress(t, s, boardWidth))
	assert.Equal(t, catalog.SortYear, files.AlbumQueries[len(files.AlbumQueries)-1].Sort)
	assert.NoError(t, lineupOf(s).reports[source.LocalKey])
}

// TestArtistAddStops covers an add stopping partway and keeping what it added: a source switch,
// which ends its requests, an add of another artist, and a source switch before any album joined,
// which sends no end.
func TestArtistAddStops(t *testing.T) {
	t.Parallel()

	t.Run("source switch", func(t *testing.T) {
		t.Parallel()

		s, ctrl, files := addingTest(t)
		next := land(t, s, step(t, pressKey(t, s, "a")))

		ctrl.EXPECT().Add(mock.Anything, albumItems(files, 0)).Return(nil).Once()
		ctrl.EXPECT().Add(mock.Anything, albumItems(files, 1)).Return(nil).Once()

		next = land(t, s, step(t, next))
		next = land(t, s, step(t, next))

		lineupOf(s).next()

		ended := step(t, land(t, s, step(t, next)))
		assert.Equal(t, panel.ToastMsg{
			Err: nil, Title: "Stopped adding Massive Attack", Body: "2 of 5 albums added", Kind: toast.Info,
		}, ended)
		assert.Empty(t, progress(t, s, boardWidth))
	})

	t.Run("another artist", func(t *testing.T) {
		t.Parallel()

		s, ctrl, files := addingTest(t)
		next := land(t, s, step(t, pressKey(t, s, "a")))

		ctrl.EXPECT().Add(mock.Anything, albumItems(files, 0)).Return(nil).Once()

		land(t, s, step(t, next))

		assert.Nil(t, pressKey(t, s, "A"), "the same artist goes on")

		s.artists.Move("k")

		started := pressKey(t, s, "a")
		require.NotNil(t, started)

		batch, ok := started().(tea.BatchMsg)
		require.True(t, ok, "the stop's end and the new listing")
		require.Len(t, batch, 2)
		assert.Equal(t, panel.ToastMsg{
			Err: nil, Title: "Stopped adding Massive Attack", Body: "1 of 5 albums added", Kind: toast.Info,
		}, batch[0]())
	})

	t.Run("before any album", func(t *testing.T) {
		t.Parallel()

		s, _, _ := addingTest(t)
		listing := pressKey(t, s, "a")

		lineupOf(s).next()

		assert.Nil(t, land(t, s, step(t, listing)), "nothing joined, so nothing to tell")
		assert.Empty(t, progress(t, s, boardWidth))
	})
}

// TestArtistAddFailures covers an add that cannot go on: albums that cannot be listed or loaded,
// which set the source's status, and the controller refusing an album, which does not.
func TestArtistAddFailures(t *testing.T) {
	t.Parallel()

	t.Run("listing", func(t *testing.T) {
		t.Parallel()

		s, _, files := addingTest(t)
		listing := pressKey(t, s, "a")

		files.Err = errWindowLoad

		ended, ok := step(t, land(t, s, step(t, listing))).(panel.ToastMsg)
		require.True(t, ok)
		require.ErrorIs(t, ended.Err, errWindowLoad)
		assert.Equal(t, "Could not add Massive Attack", ended.Title)
		assert.Equal(t, toast.LogBody, ended.Body, "no album joined, and the albums were never listed")
		assert.Equal(t, toast.Error, ended.Kind)
		assert.ErrorIs(t, lineupOf(s).reports[source.LocalKey], errWindowLoad)
	})

	t.Run("album", func(t *testing.T) {
		t.Parallel()

		s, ctrl, files := addingTest(t)
		next := land(t, s, step(t, pressKey(t, s, "a")))

		ctrl.EXPECT().Add(mock.Anything, albumItems(files, 0)).Return(nil).Once()

		next = land(t, s, step(t, next))
		files.Err = errWindowLoad

		ended, ok := step(t, land(t, s, step(t, next))).(panel.ToastMsg)
		require.True(t, ok)
		require.ErrorIs(t, ended.Err, errWindowLoad)
		assert.Equal(t, "1 of 5 albums added · "+toast.LogBody, ended.Body)
		assert.ErrorIs(t, lineupOf(s).reports[source.LocalKey], errWindowLoad)
	})

	t.Run("refused", func(t *testing.T) {
		t.Parallel()

		s, ctrl, files := addingTest(t)
		next := land(t, s, step(t, pressKey(t, s, "a")))

		ctrl.EXPECT().Add(mock.Anything, albumItems(files, 0)).Return(errWindowLoad).Once()

		ended, ok := step(t, land(t, s, step(t, next))).(panel.ToastMsg)
		require.True(t, ok)
		require.ErrorIs(t, ended.Err, errWindowLoad)
		assert.Equal(t, toast.LogBody, ended.Body, "no album joined")
		assert.NoError(t, lineupOf(s).reports[source.LocalKey], "a refusal leaves the source's status")
	})
}

// TestArtistAddProgressFits covers the progress the border has room for beside the title and the
// source picker: the whole text, then the count alone, then the glyph alone, then none. An artist
// with one album reads album.
func TestArtistAddProgressFits(t *testing.T) {
	t.Parallel()

	s, _, _ := addingTest(t)
	land(t, s, step(t, pressKey(t, s, "a")))

	for width, want := range map[int]string{
		59: "◐ adding 1 of 5 albums",
		58: "◐ 1 of 5",
		45: "◐ 1 of 5",
		44: "◐",
		38: "◐",
		37: "",
	} {
		assert.Equal(t, want, progress(t, s, width), "width %d", width)
	}

	s.add.albums = s.add.albums[:1]
	assert.Equal(t, "◐ adding 1 of 1 album", progress(t, s, boardWidth))
}
