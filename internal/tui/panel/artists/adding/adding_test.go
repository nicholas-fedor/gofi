// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package adding

import (
	"context"
	"errors"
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
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	viewmocks "github.com/nicholas-fedor/gofi/internal/tui/panel/view/mocks"
)

// fakeLineup is a lineup an add runs in, which keeps the outcome each source last reported in
// the current generation.
type fakeLineup struct {
	// ctx is the current generation's context.
	ctx context.Context //nolint:containedctx // The generation's requests stop together when the next one starts.
	// cancel ends ctx.
	cancel context.CancelFunc
	// reports holds the outcome each source last reported in the current generation.
	reports map[string]error
	// gen is the current generation.
	gen uint64
}

// The fake serves the add.
var _ view.Lineup = (*fakeLineup)(nil)

// errWindowLoad is the failure of a source that cannot be reached.
var errWindowLoad = errors.New("connection refused")

// Copy and sizes of the Artists board, whose top border also shows the progress of an add.
const (
	// boardAlbums is how many albums Massive Attack has on the Artists board.
	boardAlbums = 5
	// boardWidth is the width of the board's main panel.
	boardWidth = 96
	// boardRows is how many list rows each column shows on the board.
	boardRows = 24
	// boardTitle is the title of the board's panel.
	boardTitle = "Artists"
)

// Generation returns the current generation.
//
// Returns:
//   - context.Context: the generation's context.
//   - uint64: the generation.
func (l *fakeLineup) Generation() (context.Context, uint64) {
	return l.ctx, l.gen
}

// Report keeps the outcome of a call made in the current generation, as the lineup keeps a
// status. It drops one from another generation or one the generation canceled.
//
// Parameters:
//   - gen: the generation the call was made in.
//   - key: the source's key.
//   - err: the call's failure, or nil.
func (l *fakeLineup) Report(gen uint64, key string, err error) {
	if gen != l.gen || errors.Is(err, context.Canceled) {
		return
	}

	l.reports[key] = err
}

// next starts a new generation, as a refresh or a source switch does. The new generation
// cancels the requests of the one before it.
func (l *fakeLineup) next() {
	l.cancel()
	//nolint:fatcontext // Each generation derives from the test's context, never from the one before it.
	l.ctx, l.cancel = context.WithCancel(context.WithoutCancel(l.ctx))
	l.gen++
}

// lineupOf returns the fake lineup a test add runs in.
//
// Parameters:
//   - a: a test add.
//
// Returns:
//   - *fakeLineup: the lineup.
func lineupOf(a *State) *fakeLineup {
	lineup, _ := a.lineup.(*fakeLineup)

	return lineup
}

// addingTest returns an add over the Artists board's local files, in generation 1, where each of
// Massive Attack's five albums has one track of its own.
//
// Returns:
//   - *State: the add.
//   - *viewmocks.MockPlayer: the controller mock.
//   - *library.ArtistsBrowser: the local files' browser.
func addingTest(t *testing.T) (*State, *viewmocks.MockPlayer, *library.ArtistsBrowser) {
	t.Helper()

	files := library.ArtistsBoard()
	ctrl := viewmocks.NewMockPlayer(t)
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)

	for i := range boardAlbums {
		ref := "album-" + strconv.Itoa(i)
		files.TrackLists[ref] = []catalog.Track{{Source: source.LocalKey, Ref: ref + "/1", Title: ref}}
	}

	lineup := &fakeLineup{ctx: ctx, cancel: cancel, reports: map[string]error{}, gen: 1}

	return New(lineup, ctrl), ctrl, files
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

// pressKey starts adding the artist at a row of the board's listing, as a or A on it does, in the
// year order the local files offer an artist's albums in. It returns what the add starts without
// running it.
//
// Parameters:
//   - t: the test.
//   - a: the add.
//   - files: the local files' browser.
//   - row: the artist's row.
//
// Returns:
//   - tea.Cmd: what the add starts.
func pressKey(t *testing.T, a *State, files *library.ArtistsBrowser, row int) tea.Cmd {
	t.Helper()

	require.Less(t, row, len(files.ArtistList))

	return a.StartAdd(&files.ArtistList[row], source.LocalKey, files, catalog.SortYear)
}

// step runs a command, which must be one command, and returns its message without passing it on.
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

// land passes a message to the add, and fails the test unless it is an answer for the add.
//
// Parameters:
//   - t: the test.
//   - a: the add.
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: what the add starts.
func land(t *testing.T, a *State, msg tea.Msg) tea.Cmd {
	t.Helper()

	switch msg := msg.(type) {
	case AddListedMsg:
		return a.LandListed(&msg)
	case AddedMsg:
		return a.LandAdded(&msg)
	default:
		require.Failf(t, "not an answer of the add", "%T", msg)

		return nil
	}
}

// progress returns the text the board panel's top border shows before the source picker, or ""
// for none.
//
// Parameters:
//   - t: the test.
//   - a: the add.
//   - width: the panel's width.
//
// Returns:
//   - string: the progress.
func progress(t *testing.T, a *State, width int) string {
	t.Helper()

	pal := designtest.Palette(t)
	picker := []style.Segment{{Style: pal.Style(theme.TextMuted, theme.Background, false), Text: "source Local ▾"}}
	panel := style.Panel{
		Title: boardTitle, Count: strconv.Itoa(library.ArtistsCount), Picked: "", Footer: "", Background: theme.Background,
		Toolbar: nil, Menus: nil, CountCells: 0, Dashes: 0, Focused: true,
	}
	menus := a.AddMenus(&layout.Rect{Col: 0, Row: 0, Width: width, Height: boardRows}, picker, &panel, pal)

	if len(menus) == len(picker) {
		return ""
	}

	require.Len(t, menus, len(picker)+2)
	assert.Equal(t, style.Separator, menus[1].Text)
	assert.Equal(t, pal.Style(theme.Accent, theme.Background, true), menus[0].Style, "the progress is in the accent")

	return menus[0].Text
}

// TestArtistAddSteps covers an artist's albums joining the queue one at a time, each once its
// tracks load, in the order the Albums column lists them. The progress shows which album is
// being added. It clears once the last has joined, with no message of its end.
func TestArtistAddSteps(t *testing.T) {
	t.Parallel()

	a, ctrl, files := addingTest(t)
	listing := step(t, pressKey(t, a, files, library.ArtistsArtistRow))

	assert.Empty(t, progress(t, a, boardWidth), "no progress before the albums are listed")

	next := land(t, a, listing)

	for album := range boardAlbums {
		want := "◐ adding " + strconv.Itoa(album+1) + " of 5 albums"
		assert.Equal(t, want, progress(t, a, boardWidth))

		ctrl.EXPECT().Add(mock.Anything, albumItems(files, album)).Return(nil).Once()

		next = land(t, a, step(t, next))
	}

	assert.Nil(t, next, "the last album ends the add quietly")
	assert.Empty(t, progress(t, a, boardWidth))
	assert.Equal(t, catalog.SortYear, files.AlbumQueries[len(files.AlbumQueries)-1].Sort)
	assert.NoError(t, lineupOf(a).reports[source.LocalKey])
}

// TestArtistAddStops covers an add stopping partway and keeping what it added: a source switch,
// which ends its requests, an add of another artist, and a source switch before any album joined,
// which sends no end.
func TestArtistAddStops(t *testing.T) {
	t.Parallel()

	t.Run("source switch", func(t *testing.T) {
		t.Parallel()

		a, ctrl, files := addingTest(t)
		next := land(t, a, step(t, pressKey(t, a, files, library.ArtistsArtistRow)))

		ctrl.EXPECT().Add(mock.Anything, albumItems(files, 0)).Return(nil).Once()
		ctrl.EXPECT().Add(mock.Anything, albumItems(files, 1)).Return(nil).Once()

		next = land(t, a, step(t, next))
		next = land(t, a, step(t, next))

		lineupOf(a).next()

		ended := step(t, land(t, a, step(t, next)))
		assert.Equal(t, ask.ToastMsg{
			Err: nil, Title: "Stopped adding Massive Attack", Body: "2 of 5 albums added", Kind: ask.Info,
		}, ended)
		assert.Empty(t, progress(t, a, boardWidth))
	})

	t.Run("another artist", func(t *testing.T) {
		t.Parallel()

		a, ctrl, files := addingTest(t)
		next := land(t, a, step(t, pressKey(t, a, files, library.ArtistsArtistRow)))

		ctrl.EXPECT().Add(mock.Anything, albumItems(files, 0)).Return(nil).Once()

		land(t, a, step(t, next))

		assert.Nil(t, pressKey(t, a, files, library.ArtistsArtistRow), "the same artist goes on")

		started := pressKey(t, a, files, library.ArtistsArtistRow-1)
		require.NotNil(t, started)

		batch, ok := started().(tea.BatchMsg)
		require.True(t, ok, "the stop's end and the new listing")
		require.Len(t, batch, 2)
		assert.Equal(t, ask.ToastMsg{
			Err: nil, Title: "Stopped adding Massive Attack", Body: "1 of 5 albums added", Kind: ask.Info,
		}, batch[0]())
	})

	t.Run("before any album", func(t *testing.T) {
		t.Parallel()

		a, _, files := addingTest(t)
		listing := pressKey(t, a, files, library.ArtistsArtistRow)

		lineupOf(a).next()

		assert.Nil(t, land(t, a, step(t, listing)), "nothing joined, so nothing to tell")
		assert.Empty(t, progress(t, a, boardWidth))
	})
}

// TestArtistAddFailures covers an add that cannot go on: albums that cannot be listed or loaded,
// which set the source's status, and the controller refusing an album, which does not.
func TestArtistAddFailures(t *testing.T) {
	t.Parallel()

	t.Run("listing", func(t *testing.T) {
		t.Parallel()

		a, _, files := addingTest(t)
		listing := pressKey(t, a, files, library.ArtistsArtistRow)

		files.Err = errWindowLoad

		ended, ok := step(t, land(t, a, step(t, listing))).(ask.ToastMsg)
		require.True(t, ok)
		require.ErrorIs(t, ended.Err, errWindowLoad)
		assert.Equal(t, "Could not add Massive Attack", ended.Title)
		assert.Equal(t, ask.FailureBody(nil), ended.Body, "no album joined, and the albums were never listed")
		assert.Equal(t, ask.Error, ended.Kind)
		assert.ErrorIs(t, lineupOf(a).reports[source.LocalKey], errWindowLoad)
	})

	t.Run("album", func(t *testing.T) {
		t.Parallel()

		a, ctrl, files := addingTest(t)
		next := land(t, a, step(t, pressKey(t, a, files, library.ArtistsArtistRow)))

		ctrl.EXPECT().Add(mock.Anything, albumItems(files, 0)).Return(nil).Once()

		next = land(t, a, step(t, next))
		files.Err = errWindowLoad

		ended, ok := step(t, land(t, a, step(t, next))).(ask.ToastMsg)
		require.True(t, ok)
		require.ErrorIs(t, ended.Err, errWindowLoad)
		assert.Equal(t, "1 of 5 albums added · "+ask.FailureBody(nil), ended.Body)
		assert.ErrorIs(t, lineupOf(a).reports[source.LocalKey], errWindowLoad)
	})

	t.Run("refused", func(t *testing.T) {
		t.Parallel()

		a, ctrl, files := addingTest(t)
		next := land(t, a, step(t, pressKey(t, a, files, library.ArtistsArtistRow)))

		ctrl.EXPECT().Add(mock.Anything, albumItems(files, 0)).Return(errWindowLoad).Once()

		ended, ok := step(t, land(t, a, step(t, next))).(ask.ToastMsg)
		require.True(t, ok)
		require.ErrorIs(t, ended.Err, errWindowLoad)
		assert.Equal(t, ask.FailureBody(nil), ended.Body, "no album joined")
		assert.NoError(t, lineupOf(a).reports[source.LocalKey], "a refusal leaves the source's status")
	})
}

// TestArtistAddProgressFits covers the progress the border has room for beside the title and the
// source picker: the whole text, then the count alone, then the glyph alone, then none. An artist
// with one album reads album.
func TestArtistAddProgressFits(t *testing.T) {
	t.Parallel()

	a, _, files := addingTest(t)
	land(t, a, step(t, pressKey(t, a, files, library.ArtistsArtistRow)))

	for width, want := range map[int]string{
		59: "◐ adding 1 of 5 albums",
		58: "◐ 1 of 5",
		45: "◐ 1 of 5",
		44: "◐",
		38: "◐",
		37: "",
	} {
		assert.Equal(t, want, progress(t, a, width), "width %d", width)
	}

	a.albums = a.albums[:1]
	assert.Equal(t, "◐ adding 1 of 1 album", progress(t, a, boardWidth))
}
