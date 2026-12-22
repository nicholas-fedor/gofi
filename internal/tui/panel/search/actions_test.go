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

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	viewmocks "github.com/nicholas-fedor/gofi/internal/tui/panel/view/mocks"
)

// Keys and refs of the SoundCloud tracks the tests find.
const (
	// soundcloudKey is the key of the SoundCloud source.
	soundcloudKey = accounts.SoundCloudKey
	// previewRef is the track SoundCloud serves as a preview alone.
	previewRef = "soundcloud:tracks:902"
	// playsRef is a track SoundCloud plays in full.
	playsRef = "soundcloud:tracks:1"
)

// errRefused is the controller's refusal in the tests.
var errRefused = errors.New("refused")

// callNow returns a Call that runs a controller call in its command under the test's context. The
// command delivers the call's failure, or nil.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - func(func(context.Context) error) tea.Cmd: the caller.
func callNow(t *testing.T) func(fn func(ctx context.Context) error) tea.Cmd {
	t.Helper()

	return func(fn func(ctx context.Context) error) tea.Cmd {
		return func() tea.Msg { return fn(t.Context()) }
	}
}

// loadNow returns a load that loads the items and hands them on at once, under the test's context,
// and delivers the failure of either as its message.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - func(string, uint64, func(context.Context) ([]queue.Item, error), func(context.Context,
//     []queue.Item) error) tea.Cmd: the loader.
func loadNow(t *testing.T) func(
	key string, gen uint64, items func(ctx context.Context) ([]queue.Item, error),
	act func(ctx context.Context, items []queue.Item) error,
) tea.Cmd {
	t.Helper()

	return func(
		_ string, _ uint64, items func(ctx context.Context) ([]queue.Item, error),
		act func(ctx context.Context, items []queue.Item) error,
	) tea.Cmd {
		return func() tea.Msg {
			loaded, err := items(t.Context())
			if err != nil {
				return err
			}

			if err := act(t.Context(), loaded); err != nil {
				return err
			}

			return nil
		}
	}
}

// lineupOf returns the view's lineup fake.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//
// Returns:
//   - *fakeLineup: the lineup.
func lineupOf(t *testing.T, s *State) *fakeLineup {
	t.Helper()

	lineup, ok := s.deps.Lineup.(*fakeLineup)
	require.True(t, ok)

	return lineup
}

// run runs a command and returns its message.
//
// Parameters:
//   - t: the test.
//   - cmd: the command.
//
// Returns:
//   - tea.Msg: the message.
func run(t *testing.T, cmd tea.Cmd) tea.Msg {
	t.Helper()
	require.NotNil(t, cmd)

	return cmd()
}

// navidromeState returns a search scoped to no source, with the controller ctrl. Navidrome answered
// it with an artist, an album, and two tracks.
//
// Parameters:
//   - t: the test.
//   - ctrl: the player.
//
// Returns:
//   - *State: the view.
func navidromeState(t *testing.T, ctrl view.Player) *State {
	t.Helper()

	s := newStateWith(t, library.IdleSearchMembers(t), &view.Runtime{Player: ctrl, Call: callNow(t), Load: loadNow(t)})
	s.Resize(panelOf(30))
	require.NotNil(t, s.setQuery("boards"))
	require.Len(t, s.tick(tickMsg{gen: s.gen}), 3)

	msg := answerMsg{key: library.SearchNavidromeKey, gen: s.gen}
	msg.answer.Results = library.NavidromeSearchResults()
	s.answer(&msg)

	return s
}

// previewGone reports the preview as held back and every other track as playing in full.
//
// Parameters:
//   - ref: the track's ref.
//
// Returns:
//   - catalog.Availability: how much of it plays.
func previewGone(_, ref string) catalog.Availability {
	if ref == previewRef {
		return catalog.PreviewOnly
	}

	return catalog.Available
}

// heldState returns a search of SoundCloud that found the preview and then a track that plays.
// The tracks are checked with gone, and the player and its calls are those rt gives.
//
// Parameters:
//   - t: the test.
//   - gone: tells how much of a track plays.
//   - rt: gives the player and its calls.
//
// Returns:
//   - *State: the view.
func heldState(t *testing.T, gone func(key, ref string) catalog.Availability, rt *view.Runtime) *State {
	t.Helper()

	found := catalog.Results{Tracks: []catalog.Track{
		{Source: soundcloudKey, Ref: previewRef, Title: "Teaser"},
		{Source: soundcloudKey, Ref: playsRef, Title: "Night Drive"},
	}}

	rt.Gone = gone
	s := newStateWith(t, []search.Participant{{
		Searcher: &library.Searcher{Reply: library.AnswerWith(0, found, nil)}, Key: soundcloudKey,
		Name: "SoundCloud", InSearch: true,
	}}, rt)
	s.Resize(panelOf(30))
	require.NotNil(t, s.setQuery("night"))
	s.tick(tickMsg{gen: s.gen})
	s.answer(&answerMsg{key: soundcloudKey, answer: search.Answer{Results: found}, gen: s.gen})

	return s
}

// TestEnterAndAdd covers enter and a on each kind of match.
//
// A track plays or joins the queue through the player. An album's tracks load from its own source
// and play or join the queue. Enter on an artist sends the caller the message that opens the
// artist's albums, and an artist is not added to the queue.
//
// No match does nothing, and neither does an album of a source no longer listed.
func TestEnterAndAdd(t *testing.T) {
	t.Parallel()

	ctrl := viewmocks.NewMockPlayer(t)
	s := navidromeState(t, ctrl)
	found := library.NavidromeSearchResults()

	assert.Equal(t, view.OpenArtistMsg{Artist: found.Artists[0]}, run(t, s.enter()))
	assert.Nil(t, s.enqueue(view.AddToQueue), "an artist adds nothing")

	s.list.Select(rowOf(t, s, library.SearchNavidromeKey, "ALBUMS", 0))
	assert.Nil(t, s.enter(), "the album's source is not listed")

	browser := &library.AlbumsBrowser{Tracks: found.Tracks[:1]}
	lineupOf(t, s).conns[library.SearchNavidromeKey] = source.Connection{
		Key: library.SearchNavidromeKey, Browser: browser,
	}

	items := []queue.Item{queue.ItemOf(found.Tracks[1])}

	mock.InOrder(
		ctrl.EXPECT().Play(mock.Anything, mock.Anything, 0).Return(nil).Once(),
		ctrl.EXPECT().Add(mock.Anything, mock.Anything).Return(nil).Once(),
		ctrl.EXPECT().Play(mock.Anything, items, 0).Return(nil).Once(),
		ctrl.EXPECT().Add(mock.Anything, items).Return(errRefused).Once(),
	)

	assert.Nil(t, run(t, s.enter()))
	assert.Nil(t, run(t, s.enqueue(view.AddToQueue)))
	assert.Equal(t, []string{found.Albums[0].Ref, found.Albums[0].Ref}, browser.Refs, "the album's tracks load")

	s.list.Select(rowOf(t, s, library.SearchNavidromeKey, "TRACKS", 1))
	assert.Nil(t, run(t, s.enter()))

	err, ok := run(t, s.enqueue(view.AddToQueue)).(error)
	require.True(t, ok)
	require.ErrorIs(t, err, errRefused)
	require.ErrorContains(t, err, "add: ")

	s.stop(s.list.Scope())
	assert.Nil(t, s.enter(), "no match plays nothing")
	assert.Nil(t, s.enqueue(view.AddToQueue), "no match adds nothing")
}

// TestPlaylistActions covers enter and a on a playlist, whose tracks load from its own source and
// play or join the queue. A playlist of a source no longer listed loads nothing.
func TestPlaylistActions(t *testing.T) {
	t.Parallel()

	ctrl := viewmocks.NewMockPlayer(t)
	found := library.YouTubeSearchResults()
	s := newStateWith(t, nil, &view.Runtime{Player: ctrl, Call: callNow(t)})
	s.deps.LoadPlaylist = loadNow(t)
	youtube := []search.Participant{{Searcher: nil, Key: accounts.YouTubeKey, Name: "YouTube", InSearch: true}}
	s.list.Restart("", youtube, youtube)
	require.True(t, s.list.Answer(accounts.YouTubeKey, &search.Answer{Results: found}))
	s.list.Select(rowOf(t, s, accounts.YouTubeKey, "PLAYLISTS", 2))

	assert.Nil(t, s.enter(), "the playlist's source is not listed")

	lister := &playlists.PlaylistLister{Tracks: found.Tracks[:1]}
	lineupOf(t, s).conns[accounts.YouTubeKey] = source.Connection{Key: accounts.YouTubeKey, Lists: lister}

	mock.InOrder(
		ctrl.EXPECT().Play(mock.Anything, mock.Anything, 0).Return(nil).Once(),
		ctrl.EXPECT().Add(mock.Anything, mock.Anything).Return(nil).Once(),
	)

	assert.Nil(t, run(t, s.enter()))
	assert.Nil(t, run(t, s.enqueue(view.AddToQueue)))
	assert.Equal(t, []string{found.Playlists[2].Ref, found.Playlists[2].Ref}, lister.Asked)
}

// TestSearchEnterHeldBack covers enter and a on a search's track the source serves as a preview
// alone, or cannot play, which neither plays nor queues it. On a track that plays, they do.
func TestSearchEnterHeldBack(t *testing.T) {
	t.Parallel()

	ctrl := viewmocks.NewMockPlayer(t)
	ctrl.EXPECT().Play(mock.Anything, mock.Anything, 0).Return(nil).Once()

	s := heldState(t, previewGone, &view.Runtime{Player: ctrl, Call: callNow(t)})
	s.list.Select(rowOf(t, s, soundcloudKey, "TRACKS", 0))

	assert.Nil(t, s.enter(), "enter on a preview plays nothing")
	assert.Nil(t, s.enqueue(view.AddToQueue), "a on a preview queues nothing")

	s.list.Select(rowOf(t, s, soundcloudKey, "TRACKS", 1))
	assert.Nil(t, run(t, s.enter()), "enter on a track that plays plays it")
}

// TestPlayItemsFailure covers a refused play reporting why, with what it did.
func TestPlayItemsFailure(t *testing.T) {
	t.Parallel()

	ctrl := viewmocks.NewMockPlayer(t)
	ctrl.EXPECT().Play(mock.Anything, mock.Anything, 0).Return(errRefused).Once()

	err := playItems(t.Context(), ctrl, nil)
	require.ErrorIs(t, err, errRefused)
	assert.ErrorContains(t, err, "play: ")
}

// TestScopeKeys covers the keys that change the scope. ] and [ cycle it.
//
// The see all key scopes a search of every source to the group under the cursor, and does nothing
// once one source is in scope. The all sources key goes back to every source, and other keys keep
// the scope.
func TestScopeKeys(t *testing.T) {
	t.Parallel()

	s := navidromeState(t, nil)
	s.list.Select(rowOf(t, s, library.SearchNavidromeKey, "ARTISTS", 0))

	assert.Nil(t, s.allSources(), "every source is in scope already")
	assert.Nil(t, s.scopeKey("x"))

	require.NotNil(t, s.scopeKey(keymap.SeeAll))
	assert.Equal(t, library.SearchNavidromeKey, s.list.Scope())
	assert.Nil(t, s.seeAll(), "one source is in scope already")

	require.NotNil(t, s.scopeKey(keymap.AllSources))
	assert.Empty(t, s.list.Scope())

	require.NotNil(t, s.scopeKey("]"))
	assert.Equal(t, "local", s.list.Scope())

	require.NotNil(t, s.scopeKey("["))
	assert.Empty(t, s.list.Scope())

	s.stop(s.list.Scope())
	assert.Nil(t, s.seeAll(), "no row has a group to scope to")
}
