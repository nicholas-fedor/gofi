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
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
)

// TestSearchSeeAll covers the see all key: in a search of every source, the right arrow scopes
// the search to the source of the group under the cursor, which asks it for 50 matches of each
// kind, and the left arrow goes back to every source. Neither does anything where it does not
// apply.
func TestSearchSeeAll(t *testing.T) {
	t.Parallel()

	m, _, fakes := searchModel(t)
	fakes.searchers[navidromeKey].reply = answerWith(0, navidromeResults(), nil)

	searched(t, m, "boards")
	send(m, keyCode(tea.KeyDown))

	assert.Nil(t, send(m, keyCode(tea.KeyLeft)), "every source is in scope already")

	drain(t, m, send(m, keyCode(tea.KeyRight)))

	assert.Equal(t, navidromeKey, m.view.search.scope)
	assert.Contains(t, headerRow(m), "Navidrome ▾")

	_, limits := fakes.searchers[navidromeKey].asked()
	assert.Equal(t, []int{searchLimitAll, searchLimitOne}, limits)

	assert.Nil(t, send(m, keyCode(tea.KeyRight)), "one source is in scope already")

	drain(t, m, send(m, keyCode(tea.KeyLeft)))

	assert.Empty(t, m.view.search.scope)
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
	found := sources.Results{Artists: nil, Albums: nil, Tracks: boardResults().Tracks[:2]}
	fakes.searchers[local.Name].reply = answerWith(0, found, nil)
	fakes.searchers[navidromeKey].reply = answerWith(0, navidromeResults(), nil)

	navidrome := fakes.browsers[navidromeKey]
	navidrome.tracks = navidromeResults().Tracks

	searched(t, m, "boards")
	send(m, keyCode(tea.KeyDown))
	send(m, keyCode(tea.KeyTab))

	line, ok := m.view.search.selected()
	require.True(t, ok)
	assert.Equal(t, "Navidrome", m.view.search.groups[line.group].source.Name, "tab goes to the next group")

	track := []playback.Item{boardResults().Tracks[0].Item()}
	album := albumQueue(navidrome.tracks)

	mock.InOrder(
		ctrl.EXPECT().Play(mock.Anything, track, 0).Return(nil).Once(),
		ctrl.EXPECT().Add(mock.Anything, track).Return(nil).Once(),
		ctrl.EXPECT().Play(mock.Anything, album, 0).Return(nil).Once(),
		ctrl.EXPECT().Add(mock.Anything, album).Return(nil).Once(),
	)

	m.view.search.cursor = searchPick{key: local.Name, kind: kindTrack, index: 0}

	_, ok = m.view.search.selectedTrack()
	require.True(t, ok)

	assert.Nil(t, press(t, m, keyCode(tea.KeyEnter)))
	assert.Nil(t, press(t, m, keyRune('a')))

	m.view.search.cursor = searchPick{key: navidromeKey, kind: kindAlbum, index: 0}

	picked, ok := m.view.search.selectedAlbum()
	require.True(t, ok)
	require.Equal(t, "al-1", picked.Ref)

	_, gen := m.lineup.generation()
	done := tracksMsg{loadErr: nil, playErr: nil, key: navidromeKey, gen: gen}

	assert.Equal(t, done, press(t, m, keyCode(tea.KeyEnter)))
	assert.Equal(t, done, press(t, m, keyRune('a')))
	assert.Equal(t, []string{"al-1", "al-1"}, navidrome.refs)
	assert.Empty(t, fakes.browsers[local.Name].refs)

	m.view.search.cursor = searchPick{key: navidromeKey, kind: kindArtist, index: 0}
	assert.Nil(t, send(m, keyRune('a')))

	src, ok := m.lineup.active()
	require.True(t, ok)
	assert.Equal(t, local.Name, src.Key)
	assert.True(t, m.view.searching)
}

// TestSearchActionsNeedAResult covers the search actions doing nothing with no result under the
// cursor, and an album whose source the TUI does not list loading nothing.
func TestSearchActionsNeedAResult(t *testing.T) {
	t.Parallel()

	m, _, _ := searchModel(t)

	assert.Nil(t, m.searchEnter())
	assert.Nil(t, m.searchAdd())
	assert.Nil(t, m.seeAll())
	assert.Nil(t, m.foundAlbum("gone:9", "al-1", playAll))
}

// TestSearchPlaylists covers a YouTube group in a search of every source: its tracks show as
// VIDEOS with their channels, its playlists as PLAYLISTS with their owners and video counts,
// and enter and a on a playlist load its videos from its own source, which need not be the
// active one, then play them or add them to the queue.
func TestSearchPlaylists(t *testing.T) {
	t.Parallel()

	lister := newFakePlaylists()
	m, ctrl := playlistsModel(t, lister)

	found := youtubeResults()
	youtube, ok := m.lineup.list[1].Searcher.(*fakeSearcher)
	require.True(t, ok)

	youtube.reply = answerWith(0, found, nil)

	searched(t, m, "teardrop")
	send(m, keyCode(tea.KeyDown))

	frame := plainFrame(m)
	assert.Contains(t, frame, "YouTube 20")
	assert.Contains(t, frame, "VIDEOS 10")
	assert.Contains(t, frame, "Massive Attack - Topic")
	assert.Contains(t, frame, "PLAYLISTS 10")
	assert.Contains(t, frame, "Chill Nation · 50 videos")
	assert.NotContains(t, frame, "Trip Hop Essentials", "a search of every source shows five playlists")

	items := playlistQueue(lister.videos, playback.Origin{Source: boardYouTubeKey, Ref: found.Playlists[2].Ref})

	mock.InOrder(
		ctrl.EXPECT().Play(mock.Anything, items, 0).Return(nil).Once(),
		ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Once(),
	)

	m.view.search.cursor = searchPick{key: boardYouTubeKey, kind: kindPlaylist, index: 2}

	picked, ok := m.view.search.selectedPlaylist()
	require.True(t, ok)
	assert.Equal(t, "Songs Like Teardrop", picked.Title)

	_, gen := m.lineup.generation()
	done := tracksMsg{loadErr: nil, playErr: nil, key: boardYouTubeKey, gen: gen, playlist: true}

	assert.Equal(t, done, press(t, m, keyCode(tea.KeyEnter)))
	assert.Equal(t, done, press(t, m, keyRune('a')))
	assert.Equal(t, []string{picked.Ref, picked.Ref}, lister.lists)

	_, ok = m.view.search.selectedTrack()
	assert.False(t, ok, "the cursor is on a playlist")

	m.view.search.cursor = searchPick{key: boardYouTubeKey, kind: kindTrack, index: 0}

	_, ok = m.view.search.selectedPlaylist()
	assert.False(t, ok, "the cursor is on a video")
}
