// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"context"
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source/search"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/search/mocks"
)

// errRefused is the controller's refusal in the tests.
var errRefused = errors.New("refused")

// callNow returns a Call that runs a controller call in its command under the test's context. The
// command delivers the call's failure, or nil.
func callNow(t *testing.T) func(fn func(ctx context.Context) error) tea.Cmd {
	t.Helper()

	return func(fn func(ctx context.Context) error) tea.Cmd {
		return func() tea.Msg { return fn(t.Context()) }
	}
}

// run runs a command and returns its message.
func run(t *testing.T, cmd tea.Cmd) tea.Msg {
	t.Helper()
	require.NotNil(t, cmd)

	return cmd()
}

// navidromeState returns a search scoped to no source, with the controller ctrl. Navidrome
// answered it with an artist, an album and two tracks.
func navidromeState(t *testing.T, ctrl Controls) *State {
	t.Helper()

	s := newStateWith(t, designtest.IdleSearchMembers(t), Deps{Ctrl: ctrl, Call: callNow(t)})
	s.Resize(30)
	require.NotNil(t, s.setQuery("boards"))
	require.Len(t, s.tick(tickMsg{gen: s.gen}), 3)

	msg := answerMsg{key: designtest.SearchNavidromeKey, gen: s.gen}
	msg.answer.Results = designtest.NavidromeSearchResults()
	s.answer(&msg)

	return s
}

// TestEnterAndAdd covers enter and a on each kind of match. A track plays or joins the queue
// through the controller. An album asks the caller to play or queue it. An artist asks the caller
// to open the artist's albums on enter and adds nothing. No match does nothing.
func TestEnterAndAdd(t *testing.T) {
	t.Parallel()

	ctrl := mocks.NewMockControls(t)
	s := navidromeState(t, ctrl)
	found := designtest.NavidromeSearchResults()

	assert.Equal(t, view.OpenArtistMsg{Artist: found.Artists[0]}, run(t, s.enter()))
	assert.Nil(t, s.add(), "an artist adds nothing")

	s.cursor = rowKey{key: designtest.SearchNavidromeKey, kind: kindAlbum, index: 0}
	assert.Equal(t, AlbumAskMsg{Album: found.Albums[0], Action: ActionPlay}, run(t, s.enter()))
	assert.Equal(t, AlbumAskMsg{Album: found.Albums[0], Action: ActionQueue}, run(t, s.add()))

	items := []playback.Item{playback.ItemOf(found.Tracks[1])}

	mock.InOrder(
		ctrl.EXPECT().Play(mock.Anything, items, 0).Return(nil).Once(),
		ctrl.EXPECT().Add(mock.Anything, items).Return(errRefused).Once(),
	)

	s.cursor = rowKey{key: designtest.SearchNavidromeKey, kind: kindTrack, index: 1}
	assert.Nil(t, run(t, s.enter()))

	err, ok := run(t, s.add()).(error)
	require.True(t, ok)
	require.ErrorIs(t, err, errRefused)
	require.ErrorContains(t, err, "add: ")

	s.stop()
	assert.Nil(t, s.enter(), "no match plays nothing")
	assert.Nil(t, s.add(), "no match adds nothing")
}

// TestPlaylistActions covers enter and a on a playlist, which ask the caller to play or queue
// its tracks.
func TestPlaylistActions(t *testing.T) {
	t.Parallel()

	found := designtest.YouTubeSearchResults()
	s := newState(t, nil)
	s.groups = []sourceGroup{{
		err: nil, source: search.Participant{Searcher: nil, Key: designtest.YouTubeKey, Name: "YouTube", InSearch: true}, results: found, took: 0, status: statusDone,
	}}
	s.cursor = rowKey{key: designtest.YouTubeKey, kind: kindPlaylist, index: 2}

	assert.Equal(t, PlaylistAskMsg{Playlist: found.Playlists[2], Action: ActionPlay}, run(t, s.enter()))
	assert.Equal(t, PlaylistAskMsg{Playlist: found.Playlists[2], Action: ActionQueue}, run(t, s.add()))
}

// TestPlayItemsFailure covers a refused play reporting why, with what it did.
func TestPlayItemsFailure(t *testing.T) {
	t.Parallel()

	ctrl := mocks.NewMockControls(t)
	ctrl.EXPECT().Play(mock.Anything, mock.Anything, 0).Return(errRefused).Once()

	err := playItems(t.Context(), ctrl, nil)
	require.ErrorIs(t, err, errRefused)
	assert.ErrorContains(t, err, "play: ")
}

// TestScopeKeys covers the keys that change the scope. ] and [ cycle it. The see all key scopes a
// search of every source to the group under the cursor, and does nothing once one source is in
// scope. The all sources key goes back to every source. Other keys keep the scope.
func TestScopeKeys(t *testing.T) {
	t.Parallel()

	s := navidromeState(t, nil)
	s.cursor = rowKey{key: designtest.SearchNavidromeKey, kind: kindArtist, index: 0}

	assert.Nil(t, s.allSources(), "every source is in scope already")
	assert.Nil(t, s.scopeKey("x"))

	require.NotNil(t, s.scopeKey(keymap.SeeAll))
	assert.Equal(t, designtest.SearchNavidromeKey, s.scope)
	assert.Nil(t, s.seeAll(), "one source is in scope already")

	require.NotNil(t, s.scopeKey(keymap.AllSources))
	assert.Empty(t, s.scope)

	require.NotNil(t, s.scopeKey("]"))
	assert.Equal(t, "local", s.scope)

	require.NotNil(t, s.scopeKey("["))
	assert.Empty(t, s.scope)

	s.stop()
	assert.Nil(t, s.seeAll(), "no row has a group to scope to")
}
