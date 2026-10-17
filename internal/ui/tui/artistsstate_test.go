// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"strconv"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// newArtistsTest returns the Artists view over the browsers, the first being the local files
// and the others servers, before it first opens. Its work runs at once under the test's
// context, a mock controller with no expectations drives it, and its albums list in the order
// a sort menu offering the local orders keeps for an artist's albums, year by default.
//
// Parameters:
//   - t: the test.
//   - rows: how many list rows each column shows.
//   - browsers: the browsers of the sources, in display order.
//
// Returns:
//   - *artistsState: the view, showing rows rows in each column.
//   - *mocks.MockControls: the controller mock.
func newArtistsTest(t *testing.T, rows int, browsers ...sources.Browser) (*artistsState, *mocks.MockControls) {
	t.Helper()

	list := make([]Source, 0, len(browsers))
	for i, browser := range browsers {
		key, name := sources.LocalKey, localName
		if i > 0 {
			key, name = "server:"+strconv.Itoa(i), "server "+strconv.Itoa(i)
		}

		list = append(list, Source{
			Browser: browser, Searcher: nil, Err: nil, Key: key, Name: name, Kind: key,
			Status: StatusUnchecked, InSearch: true,
		})
	}

	ctrl := mocks.NewMockControls(t)
	log := zerolog.Nop()

	menu := newSortMenu()
	menu.offer(local.AlbumSorts())

	s := newArtistsState(newSourceSet(t.Context(), list), &menu, ctrl, testRun(t), testCall(t), &log)
	s.resize(rows)

	return s, ctrl
}

// settleArtists runs cmd and every command the messages it delivers start, feeding the Artists
// view's own messages to s, until no command is left. It unpacks batches, as the program would.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//   - cmd: the first command, or nil.
//
// Returns:
//   - []tea.Msg: the messages that were not the view's, such as a tracksMsg, in order.
func settleArtists(t *testing.T, s *artistsState, cmd tea.Cmd) []tea.Msg {
	t.Helper()

	queue := []tea.Cmd{cmd}

	var others []tea.Msg

	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]

		if next == nil {
			continue
		}

		switch msg := next().(type) {
		case nil:
			// The command delivered nothing.
		case tea.BatchMsg:
			queue = append(queue, msg...)
		default:
			follow, ok := s.update(msg)
			if !ok {
				others = append(others, msg)
			}

			queue = append(queue, follow)
		}
	}

	return others
}

// pressArtists sends key presses to the view and settles what each starts.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//   - keys: the key presses, as [tea.KeyPressMsg.String] names them, in order.
//
// Returns:
//   - []tea.Msg: the messages that were not the view's, in order.
func pressArtists(t *testing.T, s *artistsState, keys ...string) []tea.Msg {
	t.Helper()

	others := make([]tea.Msg, 0, len(keys))

	for _, key := range keys {
		cmd, ok := s.key(key)
		require.True(t, ok, "the view takes %s", key)

		others = append(others, settleArtists(t, s, cmd)...)
	}

	return others
}

// artistsBoardState returns the Artists view as the board shows it: the local files listed, Massive
// Attack under the artist cursor, and Mezzanine under the album cursor with the Albums column in
// focus.
func artistsBoardState(t *testing.T) (*artistsState, *mocks.MockControls, *artistsBrowser) {
	t.Helper()

	files := artistsBoardBrowser()
	s, ctrl := newArtistsTest(t, artistsRows(36), files)

	settleArtists(t, s, s.open())

	for range artistsBoardArtistRow {
		pressArtists(t, s, keymap.Down)
	}

	pressArtists(t, s, "right", "j", "j")

	return s, ctrl, files
}

// TestArtistsOpen covers the first open listing the active source's first page of artists,
// picking the first artist, then its first album, and loading that album's tracks, with the
// artist count kept off the source's album count.
func TestArtistsOpen(t *testing.T) {
	t.Parallel()

	s, _, files := artistsBoardState(t)

	assert.Equal(t, []sources.ListQuery{{Offset: 0, Limit: paging.DefaultPageSize}}, files.artistQueries)

	length, more := s.artists.Length()
	assert.Equal(t, artistsBoardCount, length)
	assert.False(t, more)
	assert.Equal(t, "artist-14", s.artist.ref)
	assert.Equal(t, "album-2", s.album.ref)
	assert.Len(t, s.tracks, 11)
	assert.True(t, s.tracksDone)
	assert.Equal(t, artistsPaneAlbums, s.focus)
	assert.Equal(t, []string{"Artists", "Massive Attack"}, s.crumbs())

	src, _ := s.lineup.active()
	assert.Equal(t, StatusConnected, src.Status)

	_, counted := s.lineup.total(sources.LocalKey)
	assert.False(t, counted, "the source counts albums, not artists")
}

// TestArtistsReopen covers opening the view again keeping its listing in the same generation,
// and dropping it, with the focus and cursors back at the start, after a refresh.
func TestArtistsReopen(t *testing.T) {
	t.Parallel()

	s, _, files := artistsBoardState(t)

	assert.Nil(t, s.open(), "the listing is whole")
	assert.Equal(t, artistsBoardArtistRow, s.artistList.Cursor)

	s.lineup.refresh()
	settleArtists(t, s, s.open())

	assert.Equal(t, 0, s.artistList.Cursor)
	assert.Equal(t, artistsPaneArtists, s.focus)
	assert.Equal(t, "artist-0", s.artist.ref)
	assert.Len(t, files.artistQueries, 2)
}

// TestArtistsUnlisted covers a source that cannot list its artists: the view asks it for
// nothing and says so.
func TestArtistsUnlisted(t *testing.T) {
	t.Parallel()

	files := listingBrowser(sources.LocalKey, 10, 10)
	s, _ := newArtistsTest(t, artistsRows(36), files)

	assert.False(t, s.unlisted(), "nothing is listed before the first open")
	assert.Nil(t, s.open())
	assert.True(t, s.unlisted())
	assert.Empty(t, files.queries)
	assert.Equal(t, []string{"Artists"}, s.crumbs())
}

// TestArtistsNoSource covers the view with no source to list opening on nothing.
func TestArtistsNoSource(t *testing.T) {
	t.Parallel()

	s, _ := newArtistsTest(t, artistsRows(36))

	assert.Nil(t, s.open())
	assert.False(t, s.unlisted())
}

// TestArtistsResize covers a taller window asking for the pages the columns may now show, and
// keeping each cursor in view.
func TestArtistsResize(t *testing.T) {
	t.Parallel()

	files := artistsBoardBrowser()
	files.artists = files.artists[:paging.DefaultPageSize*3]
	files.total = sources.TotalUnknown
	s, _ := newArtistsTest(t, 10, files)

	settleArtists(t, s, s.open())
	assert.Len(t, files.artistQueries, 1)

	s.artistList = paging.Position{Cursor: 60, Offset: 60}
	settleArtists(t, s, s.resize(80))

	assert.Len(t, files.artistQueries, 2, "the taller column reaches the second page")
	assert.Equal(t, 60, s.artistList.Offset)

	s.resize(0)
	assert.Equal(t, 60, s.artistList.Cursor)
	assert.Equal(t, 24, artistsRows(36), "the board lists artists from row 4 to row 27")
	assert.Equal(t, listRows(layout.CompactMinHeight)-1, artistsRows(layout.CompactMinHeight))
}

// TestArtistsPick covers a pick ending its requests when the next one replaces it, and a pick
// of nothing asking for nothing.
func TestArtistsPick(t *testing.T) {
	t.Parallel()

	var pick artistsPick

	pick.choose(t.Context(), "a")
	first := pick.ctx

	pick.choose(t.Context(), "b")
	require.ErrorIs(t, first.Err(), context.Canceled)
	require.NoError(t, pick.ctx.Err())
	assert.Equal(t, "b", pick.ref)

	seq := pick.seq

	pick.choose(t.Context(), "")
	assert.Empty(t, pick.ref)
	assert.Equal(t, seq+1, pick.seq)

	ctx, cancel := context.WithTimeout(t.Context(), time.Hour)
	defer cancel()

	pick.choose(ctx, "d")
	pick.drop()
	assert.ErrorIs(t, pick.ctx.Err(), context.Canceled)
}

// TestArtistsInModel covers the Artists view in the model: 1 opens it on the active source's
// artists, the arrows move between its columns rather than seek, enter on a track plays its album
// from it, and ], ctrl+r and a source menu choice list the new generation from the top.
func TestArtistsInModel(t *testing.T) {
	t.Parallel()

	m, ctrl := tabsModel(t, layout.FullMinWidth, 36, artistsBoardBrowser(), artistsBoardBrowser())

	pressAndLoad(t, m, keyRune('1'))
	require.Equal(t, tabArtists, m.view.tab)

	length, _ := m.view.artists.artists.Length()
	assert.Equal(t, artistsBoardCount, length)
	assert.Contains(t, plainFrame(m), "╭─ Artists 336")

	// The mock expects no seek, so an arrow that seeks fails the test.
	pressAndLoad(t, m, keyCode(tea.KeyLeft))

	for range artistsBoardArtistRow {
		pressAndLoad(t, m, keyCode(tea.KeyDown))
	}

	assert.Equal(t, []string{tabArtists.title(), "Massive Attack"}, crumbsOf(&m.view))

	for _, key := range []tea.KeyPressMsg{keyCode(tea.KeyRight), keyRune('j'), keyRune('j'), keyCode(tea.KeyRight)} {
		pressAndLoad(t, m, key)
	}

	require.Equal(t, artistsPaneTracks, m.view.artists.focus)

	ctrl.EXPECT().Play(mock.Anything, artistsMezzanineItems(), 1).Return(nil).Once()

	pressAndLoad(t, m, keyRune('j'))
	pressAndLoad(t, m, keyCode(tea.KeyEnter))

	// steps lists each source key with the source the view lists after it.
	steps := []struct {
		keys []tea.KeyPressMsg
		key  string
	}{
		{keys: []tea.KeyPressMsg{keyRune(']')}, key: "server:1"},
		{keys: []tea.KeyPressMsg{ctrlKey('r')}, key: "server:1"},
		{keys: []tea.KeyPressMsg{ctrlKey('s'), keyRune('k'), keyCode(tea.KeyEnter)}, key: sources.LocalKey},
	}

	for _, step := range steps {
		_, before := m.lineup.generation()

		for _, key := range step.keys {
			pressAndLoad(t, m, key)
		}

		_, gen := m.lineup.generation()

		assert.Greater(t, gen, before, "the key starts a new generation")
		assert.Equal(t, gen, m.view.artists.gen, "the view lists the new generation")
		assert.Equal(t, step.key, m.view.artists.sourceKey)
		assert.Equal(t, artistsPaneArtists, m.view.artists.focus, "the view starts from the top")

		length, _ = m.view.artists.artists.Length()
		assert.Equal(t, artistsBoardCount, length)
	}
}
