// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/search"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/nowplaying"
)

// featureBoard sets up the TUI state of the add source menu, YouTube card, find, sidebar focus and
// now playing boards: the Sources board with the menu open on Jellyfin, the Sources board with the
// YouTube source of a Google account after Plex, the Albums board with the find of
// the Local albums for "blue" in its place, the Albums board with the sidebar in focus and its
// cursor on Radio, and the Now playing view with the board's audio output and the play sent to
// Last.fm and ListenBrainz.
//
// Parameters:
//   - t: the test.
//   - vw: the state to set up.
//   - board: the board's name.
//
// Returns:
//   - bool: whether board is one of them.
func featureBoard(t *testing.T, vw *view, board string) bool {
	t.Helper()

	switch board {
	case "sources-120x36-add-menu":
		vw.tab = tabSources
		vw.sources = boardSources(t)
		vw.lineup = menuEntries(vw.sources.lineup, kindAlbums)
		vw.adding = addMenu{cursor: 0, open: true}
	case "sources-120x36-youtube":
		vw.tab = tabSources
		vw.sources = youtubeSourcesBoard(t)
		vw.lineup = menuEntries(vw.sources.lineup, kindAlbums)
	case "albums-120x36-filter":
		deliver(vw.shelf.albums, 0, listingPage(designAlbums(), 0, designAlbumCount))
		vw.shelf.albumList.Cursor = 2
		vw.search = findBoardState(t, searchRows(36))
		vw.searching, vw.typing = true, true
	case "albums-120x36-sidebar-focus":
		deliver(vw.shelf.albums, 0, listingPage(designAlbums(), 0, designAlbumCount))
		// The board highlights Moon Safari, the third album, and puts the sidebar's cursor on
		// Radio, the fifth row.
		vw.shelf.albumList.Cursor = 2
		vw.focus, vw.sidebar = focusSidebar, 4
	case "now-playing-120x36":
		st := designtest.NowPlayingState()
		vw.nowPlaying = nowplaying.State{Output: designtest.NowPlayingOutput, Open: true}
		vw.scrobble.report = *designtest.Scrobbled(&st)
	default:
		return false
	}

	return true
}

// findBoardState returns the find the filter board shows: "blue" in the Local albums. Local
// answers with an artist, two albums and a track, of which the find keeps the albums, Blue Lines
// and Kind of Blue, and the answer counts the board's 18 ms. The panel is rows lines tall inside.
func findBoardState(t *testing.T, rows int) *searchState {
	t.Helper()

	found := sources.Results{
		Artists: []sources.Artist{{Source: sources.LocalKey, Ref: "Blue", Name: "Blue", Albums: 1}},
		Albums: []sources.Album{
			{Source: sources.LocalKey, Ref: "Massive Attack\x1fBlue Lines", Title: "Blue Lines", Artist: "Massive Attack", Year: 1991},
			{Source: sources.LocalKey, Ref: "Miles Davis\x1fKind of Blue", Title: "Kind of Blue", Artist: "Miles Davis", Year: 1959},
		},
		Tracks: []sources.Track{{Source: sources.LocalKey, Ref: "/music/blue.flac", Title: "Blue", Duration: designtest.MinSec(3, 0)}},
	}

	members := idleMembers(t)
	for i := range members {
		if members[i].Key == sources.LocalKey {
			members[i].Searcher = &fakeSearcher{reply: answerWith(0, found, nil)}
		}
	}

	s := newSearchState(t.Context(), members)
	s.resize(rows)
	s.find(sources.LocalKey, search.KindAlbums)
	require.NotNil(t, s.setQuery("blue"))

	answers := answersOf(t, s.tick(searchTickMsg{gen: s.gen}))
	require.Len(t, answers, 1)

	answers[0].answer.Took = 18 * time.Millisecond
	s.answer(&answers[0])

	return s
}
