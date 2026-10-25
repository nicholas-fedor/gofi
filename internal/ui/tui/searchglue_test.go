// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/search"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	searchview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/search"
)

// TestSearchSourceSet covers the source set as the Search view sees it: its participants, its
// generation, and a report that sets a source's status.
func TestSearchSourceSet(t *testing.T) {
	t.Parallel()

	m, _, _ := searchModel(t)
	set := searchSourceSet{set: m.lineup}

	assert.Equal(t, m.lineup.participants(), set.Participants())

	_, gen := set.Generation()
	_, want := m.lineup.generation()
	assert.Equal(t, want, gen)

	set.Report(gen, navidromeKey, designtest.ErrHTTP500)
	assert.Equal(t, accounts.StatusOffline, statusOfSource(t, m, navidromeKey))
}

// TestSearchAsker covers the asker asking a source through [search.Ask].
func TestSearchAsker(t *testing.T) {
	t.Parallel()

	src := &designtest.Searcher{Reply: designtest.AnswerWith(0, designtest.NavidromeSearchResults(), nil)}

	answer := searchAsker{}.Ask(t.Context(), search.Participant{Searcher: src, Key: navidromeKey}, "boards", allLimit)
	require.NoError(t, answer.Err)
	assert.Equal(t, designtest.NavidromeSearchResults(), answer.Results)

	queries, limits := src.Asked()
	assert.Equal(t, []string{"boards"}, queries)
	assert.Equal(t, []int{allLimit}, limits)
}

// TestSearchOpenAndClose covers / opening the Search view over the open tab with the input in
// focus and no tab highlighted, and esc closing it back to that tab and stopping the search, so
// the view opens empty the next time.
func TestSearchOpenAndClose(t *testing.T) {
	t.Parallel()

	m, _, _ := searchModel(t)
	selected := designtest.SGR(designtest.Palette(t).CursorBold)

	send(m, keyRune('3'))
	require.Contains(t, strings.Split(m.View().Content, "\n")[1], selected, "the Tracks tab is highlighted")

	send(m, keyRune('/'))

	require.True(t, m.view.search.Showing())
	assert.True(t, m.view.search.Typing())
	assert.Equal(t, tabTracks, m.view.tab, "the tab stays for esc to go back to")
	assert.NotContains(t, strings.Split(m.View().Content, "\n")[1], selected, "no tab is highlighted")
	assert.Contains(t, headerRow(m), "gofi › Search     ▎/ ▏")
	assert.Contains(t, headerRow(m), "all sources ▾")

	typed(m, "boards")
	require.True(t, m.view.search.Holds())
	assert.Contains(t, headerRow(m), "▎/ boards▏")

	send(m, keyCode(tea.KeyEscape))

	assert.False(t, m.view.search.Showing())
	assert.Equal(t, tabTracks, m.view.tab)
	assert.False(t, m.view.search.Holds(), "esc stops the search")
	assert.Contains(t, headerRow(m), "gofi › Tracks")

	send(m, keyRune('/'))
	assert.Contains(t, headerRow(m), "▎/ ▏", "the view opens empty")
}

// TestSearchCompactOnly covers the Search view living in the compact layout only: / does
// nothing in the mini layout, and a resize out of the compact layout stops the search.
func TestSearchCompactOnly(t *testing.T) {
	t.Parallel()

	m, _, _ := searchModel(t)

	send(m, tea.WindowSizeMsg{Width: 37, Height: 12})
	send(m, keyRune('/'))
	assert.False(t, m.view.search.Showing())

	send(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	send(m, keyRune('/'))
	typed(m, "boards")
	send(m, tea.WindowSizeMsg{Width: 37, Height: 12})

	assert.False(t, m.view.search.Showing())
	assert.False(t, m.view.search.Holds(), "leaving the compact layout stops the search")
}

// TestModelSearchDebounce covers typing through to results: each key restarts the debounce, a
// replaced query asks nothing, and the last query is asked of each source in search once, for
// 10 matches of each kind. The source out of search is never asked. The answers stream into
// their groups and set each source's status.
func TestModelSearchDebounce(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		m, _, fakes := searchModel(t)
		fakes.searchers[sources.LocalKey].Reply = designtest.AnswerWith(18*time.Millisecond, designtest.SearchResults(), nil)
		fakes.searchers[jellyfinKey].Reply = designtest.AnswerWith(30*time.Millisecond, media.Results{}, designtest.ErrHTTP500)
		fakes.searchers[navidromeKey].Reply = designtest.AnswerWith(41*time.Millisecond, designtest.NavidromeSearchResults(), nil)

		send(m, keyRune('/'))

		replaced := typed(m, "bo")

		time.Sleep(100 * time.Millisecond)

		last := typed(m, "ards")

		drain(t, m, replaced)

		for key, searcher := range fakes.searchers {
			queries, _ := searcher.Asked()
			assert.Empty(t, queries, "%s is asked nothing before the debounce of the last key ends", key)
		}

		drain(t, m, last)

		// Each source in search is asked once, with the last query.
		for _, key := range []string{sources.LocalKey, jellyfinKey, navidromeKey} {
			queries, limits := fakes.searchers[key].Asked()
			assert.Equal(t, []string{"boards"}, queries, key)
			assert.Equal(t, []int{allLimit}, limits, key)
		}

		queries, _ := fakes.searchers[plexKey].Asked()
		assert.Empty(t, queries, "Plex is not in search")

		assert.Equal(t, accounts.StatusConnected, statusOfSource(t, m, sources.LocalKey))
		assert.Equal(t, accounts.StatusOffline, statusOfSource(t, m, jellyfinKey))
		assert.Equal(t, accounts.StatusConnected, statusOfSource(t, m, navidromeKey))
		assert.Equal(t, accounts.StatusUnchecked, statusOfSource(t, m, plexKey))

		frame := plainFrame(m)
		assert.Contains(t, frame, "Search 47 results · 3 of 3 sources")
		assert.Contains(t, frame, "error: HTTP 500")
		assert.Contains(t, frame, "not in search")
	})
}

// TestSearchSeeAll covers the see all key: in a search of every source, the right arrow scopes
// the search to the source of the group under the cursor, which asks it for 50 matches of each
// kind, and the left arrow goes back to every source. Neither does anything where it does not
// apply.
func TestSearchSeeAll(t *testing.T) {
	t.Parallel()

	m, _, fakes := searchModel(t)
	fakes.searchers[navidromeKey].Reply = designtest.AnswerWith(0, designtest.NavidromeSearchResults(), nil)

	searched(t, m, "boards")
	send(m, keyCode(tea.KeyDown))

	assert.Nil(t, send(m, keyCode(tea.KeyLeft)), "every source is in scope already")

	drain(t, m, send(m, keyCode(tea.KeyRight)))

	assert.Contains(t, headerRow(m), "Navidrome ▾")

	_, limits := fakes.searchers[navidromeKey].Asked()
	assert.Equal(t, []int{allLimit, scopeLimit}, limits)

	assert.Nil(t, send(m, keyCode(tea.KeyRight)), "one source is in scope already")

	drain(t, m, send(m, keyCode(tea.KeyLeft)))

	assert.Contains(t, headerRow(m), "all sources ▾")
}

// TestSearchPlayAndAdd covers enter and a on the results. A track plays on its own or joins the
// queue through the controller. An album loads its tracks from its own source, which need not
// be the active one, then plays or joins the queue. An artist adds nothing, and the active
// source and the Search view stay.
func TestSearchPlayAndAdd(t *testing.T) {
	t.Parallel()

	m, ctrl, fakes := searchModel(t)

	// Local finds two tracks only, so every kind of Navidrome's matches fits the panel.
	found := media.Results{Artists: nil, Albums: nil, Tracks: designtest.SearchResults().Tracks[:2]}
	fakes.searchers[sources.LocalKey].Reply = designtest.AnswerWith(0, found, nil)
	fakes.searchers[navidromeKey].Reply = designtest.AnswerWith(0, designtest.NavidromeSearchResults(), nil)

	navidrome := fakes.browsers[navidromeKey]
	navidrome.tracks = designtest.NavidromeSearchResults().Tracks

	searched(t, m, "boards")
	send(m, keyCode(tea.KeyDown))

	track := []playback.Item{playback.ItemOf(designtest.SearchResults().Tracks[0])}
	album := sources.QueueItems(navidrome.tracks)

	mock.InOrder(
		ctrl.EXPECT().Play(mock.Anything, track, 0).Return(nil).Once(),
		ctrl.EXPECT().Add(mock.Anything, track).Return(nil).Once(),
		ctrl.EXPECT().Play(mock.Anything, album, 0).Return(nil).Once(),
		ctrl.EXPECT().Add(mock.Anything, album).Return(nil).Once(),
	)

	focused, ok := m.view.search.FocusedTrack()
	require.True(t, ok)
	require.Equal(t, sources.LocalKey, focused.Source)

	assert.Nil(t, press(t, m, keyCode(tea.KeyEnter)))
	assert.Nil(t, press(t, m, keyRune('a')))

	send(m, keyCode(tea.KeyTab))

	artist, ok := m.view.search.FocusedArtist()
	require.True(t, ok)
	assert.Equal(t, navidromeKey, artist.Source, "tab goes to the next group")

	send(m, keyCode(tea.KeyDown))

	picked, ok := m.view.search.FocusedAlbum()
	require.True(t, ok)
	require.Equal(t, "al-1", picked.Ref)

	_, gen := m.lineup.generation()
	done := tracksMsg{loadErr: nil, playErr: nil, key: navidromeKey, gen: gen}

	assert.Equal(t, done, pressAsk(t, m, keyCode(tea.KeyEnter)))
	assert.Equal(t, done, pressAsk(t, m, keyRune('a')))
	assert.Equal(t, []string{"al-1", "al-1"}, navidrome.refs)
	assert.Empty(t, fakes.browsers[sources.LocalKey].refs)

	send(m, keyCode(tea.KeyUp))
	assert.Nil(t, send(m, keyRune('a')), "an artist adds nothing")

	src, ok := m.lineup.active()
	require.True(t, ok)
	assert.Equal(t, sources.LocalKey, src.Key)
	assert.True(t, m.view.search.Showing())
}

// TestSearchAskElsewhere covers an album or a playlist found on a source the TUI does not list,
// which loads nothing.
func TestSearchAskElsewhere(t *testing.T) {
	t.Parallel()

	m, _, _ := searchModel(t)

	cmd, ok := m.searchAsk(searchview.AlbumAskMsg{Album: media.Album{Source: "gone:9", Ref: "al-1"}})
	assert.True(t, ok)
	assert.Nil(t, cmd)

	cmd, ok = m.searchAsk(searchview.PlaylistAskMsg{
		Playlist: media.Playlist{Source: "gone:9", Ref: "PL1"}, Action: searchview.ActionQueue,
	})
	assert.True(t, ok)
	assert.Nil(t, cmd)

	_, ok = m.searchAsk(tea.KeyPressMsg{})
	assert.False(t, ok, "a key is no ask")
}

// TestFoundAction covers what the tracks of a found album or playlist go to: the queue for
// [searchview.ActionQueue], and play otherwise.
func TestFoundAction(t *testing.T) {
	t.Parallel()

	m, ctrl, _ := searchModel(t)
	items := []playback.Item{playback.ItemOf(designtest.SearchResults().Tracks[0])}

	mock.InOrder(
		ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Once(),
		ctrl.EXPECT().Play(mock.Anything, items, 0).Return(nil).Once(),
	)

	require.NoError(t, foundAction(searchview.ActionQueue)(t.Context(), m.ctrl, items))
	require.NoError(t, foundAction(searchview.ActionPlay)(t.Context(), m.ctrl, items))
}

// TestSearchPlaylists covers a YouTube group in a search of every source: its tracks show as
// VIDEOS with their channels, its playlists as PLAYLISTS with their owners and video counts,
// and enter and a on a playlist load its videos from its own source, which need not be the
// active one, then play them or add them to the queue.
func TestSearchPlaylists(t *testing.T) {
	t.Parallel()

	lister := newFakePlaylists()
	m, ctrl := playlistsModel(t, lister)

	found := designtest.YouTubeSearchResults()
	youtube, ok := m.lineup.list[1].Searcher.(*designtest.Searcher)
	require.True(t, ok)

	youtube.Reply = designtest.AnswerWith(0, found, nil)

	searched(t, m, "teardrop")
	send(m, keyCode(tea.KeyDown))

	frame := plainFrame(m)
	assert.Contains(t, frame, "YouTube 20")
	assert.Contains(t, frame, "VIDEOS 10")
	assert.Contains(t, frame, "Massive Attack - Topic")
	assert.Contains(t, frame, "PLAYLISTS 10")
	assert.Contains(t, frame, "Chill Nation · 50 videos")
	assert.NotContains(t, frame, "Trip Hop Essentials", "a search of every source shows five playlists")

	items := playlistItems(lister.videos, media.Origin{Source: boardYouTubeKey, Ref: found.Playlists[2].Ref})

	mock.InOrder(
		ctrl.EXPECT().Play(mock.Anything, items, 0).Return(nil).Once(),
		ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Once(),
	)

	// The playlists follow the videos, and the third is Songs Like Teardrop.
	for _, onTrack := m.view.search.FocusedTrack(); onTrack; _, onTrack = m.view.search.FocusedTrack() {
		send(m, keyCode(tea.KeyDown))
	}

	send(m, keyCode(tea.KeyDown))
	send(m, keyCode(tea.KeyDown))

	_, gen := m.lineup.generation()
	done := tracksMsg{loadErr: nil, playErr: nil, key: boardYouTubeKey, gen: gen, playlist: true}

	assert.Equal(t, done, pressAsk(t, m, keyCode(tea.KeyEnter)))
	assert.Equal(t, done, pressAsk(t, m, keyRune('a')))
	assert.Equal(t, []string{found.Playlists[2].Ref, found.Playlists[2].Ref}, lister.lists)
}

// searchRig builds the model of searchModel with the mouse on and the search for "boards"
// landed, where Navidrome finds an artist, an album and two tracks.
func searchRig(t *testing.T) (*mouseRig, searchFakes) {
	t.Helper()

	m, ctrl, fakes := searchModel(t)
	fakes.searchers[navidromeKey].Reply = designtest.AnswerWith(0, designtest.NavidromeSearchResults(), nil)

	clock := &testClock{now: time.Date(2026, time.October, 9, 12, 0, 0, 0, time.UTC)}
	m.opts.Mouse = true
	m.pointer.clock = clock.read

	searched(t, m, "boards")

	return &mouseRig{m: m, ctrl: ctrl, local: nil, server: nil, tested: nil, admin: nil, clock: clock}, fakes
}

// TestSearchZones covers the Search view's results: a click moves the focus to the results and
// selects a row, the wheel moves across them, and a double-click on a track plays it.
func TestSearchZones(t *testing.T) {
	t.Parallel()

	r, _ := searchRig(t)
	require.True(t, r.m.view.search.Typing())

	r.clickText(t, "Geogaddi", 2)
	assert.False(t, r.m.view.search.Typing(), "the click moves the focus to the results")
	assert.Equal(t, "Geogaddi", focusedTitle(r.m.view.search))

	col, row := r.cellOf(t, "Geogaddi", 2)
	r.wheel(t, col, row, tea.MouseWheelDown)
	assert.Equal(t, "Music Is Math", focusedTitle(r.m.view.search))

	r.ctrl.EXPECT().Play(mock.Anything, mock.MatchedBy(func(items []playback.Item) bool {
		return len(items) == 1 && items[0].Title == "Dawn Chorus"
	}), 0).Return(nil).Once()

	col, row = r.cellOf(t, "Dawn Chorus", 2)
	r.doubleClick(t, col, row)
	assert.Equal(t, "Dawn Chorus", focusedTitle(r.m.view.search))
}

// TestSearchGroupZones covers a group's header: a click searches its source alone, and a click on
// the header while one source is searched searches every source again.
func TestSearchGroupZones(t *testing.T) {
	t.Parallel()

	r, fakes := searchRig(t)

	r.clickText(t, "Navidrome 4", 2)
	assert.Contains(t, headerRow(r.m), "Navidrome ▾")

	_, limits := fakes.searchers[navidromeKey].Asked()
	assert.Equal(t, []int{allLimit, scopeLimit}, limits)

	r.clickText(t, "Navidrome 4", 2)
	assert.Contains(t, headerRow(r.m), "all sources ▾")
}
