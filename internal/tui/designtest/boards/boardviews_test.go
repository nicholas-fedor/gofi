// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"testing"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/nowplaying"
	searchview "github.com/nicholas-fedor/gofi/internal/tui/panel/search"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/frame"
)

// featureBoard sets up the TUI state of the add source menu, YouTube card, find, sidebar focus and
// now playing boards:
//   - the Sources board with the menu open on Jellyfin.
//   - the Sources board with the YouTube source of a Google account after Plex.
//   - the Albums board with the find of the Local albums for "blue" in its place.
//   - the Albums board with the sidebar in focus and its cursor on Radio.
//   - the Now playing view with the board's audio output and the play sent to Last.fm and
//     ListenBrainz.
//
// Parameters:
//   - t: the test.
//   - vw: the state to set up.
//   - board: the board's name.
//
// Returns:
//   - bool: whether board is one of them.
func featureBoard(t *testing.T, vw *boardState, board string) bool {
	t.Helper()

	switch board {
	case "sources-120x36-add-menu":
		boardSources(t).show(vw)
		vw.views.Sources.OpenMenu()
	case "sources-120x36-youtube":
		youtubeSourcesBoard(t).show(vw)
	case "albums-120x36-filter":
		vw.views.Albums = localBoardAlbums(t, layout.FullMinWidth, 36)
		vw.search = findBoardState(t, searchRows(36))
	case "albums-120x36-sidebar-focus":
		// The board highlights Moon Safari, the third album, and puts the sidebar's cursor on
		// Queue, the fifth row.
		vw.views.Albums = localBoardAlbums(t, layout.FullMinWidth, 36)
		vw.focus = frame.FocusSidebar
		shown := registered(t, *vw)
		side := shown.regions().SidebarValues(&playback.State{})
		vw.sidebar.Open(side.Targets(36), int(panelview.TabQueue))
	case "now-playing-120x36":
		st := designtest.NowPlayingState()
		vw.nowPlaying = nowplaying.New(&panelview.Runtime{
			Ctx: nil, Run: nil, Player: nil, Lineup: nil, Favorites: nil, Call: nil, Load: nil,
			State: func() *playback.State { return &st }, Gone: nil, Now: nil,
		}, nowplaying.Deps{
			Reports: &vw.scrobble, ServiceName: scrobble.LabelOf,
			SourceName: func(key string) string { return listedOf(t, vw.lineup, (*accountstest.Accounts)(nil)).SourceTitle(key) },
		})
		vw.nowPlaying.Output = designtest.NowPlayingOutput
		vw.nowPlaying.Show()
		vw.scrobble.Take(designtest.Scrobbled(&st))
	default:
		return false
	}

	return true
}

// findBoardState returns the find the filter board shows: "blue" in the Local albums. Local answers
// with an artist, two albums and a track. The find keeps the albums, Blue Lines and Kind of Blue.
// The answer counts the board's 18 ms. The panel is rows lines tall inside.
func findBoardState(t *testing.T, rows int) *searchview.State {
	t.Helper()

	found := catalog.Results{
		Artists: []catalog.Artist{{Source: source.LocalKey, Ref: "Blue", Name: "Blue", Albums: 1}},
		Albums: []catalog.Album{
			{Source: source.LocalKey, Ref: "Massive Attack\x1fBlue Lines", Title: "Blue Lines", Artist: "Massive Attack", Year: 1991},
			{Source: source.LocalKey, Ref: "Miles Davis\x1fKind of Blue", Title: "Kind of Blue", Artist: "Miles Davis", Year: 1959},
		},
		Tracks: []catalog.Track{{Source: source.LocalKey, Ref: "/music/blue.flac", Title: "Blue", Duration: designtest.MinSec(3, 0)}},
	}

	members := library.IdleSearchMembers(t)
	for i := range members {
		if members[i].Key == source.LocalKey {
			members[i].Searcher = &library.Searcher{Reply: library.AnswerWith(0, found, nil)}
		}
	}

	return boardSearch(t, &searchBoard{
		members: members, query: "blue", findScope: source.LocalKey, findKind: catalog.KindAlbums, rows: rows,
		asker: library.SearchAsker{Took: map[string]time.Duration{source.LocalKey: 18 * time.Millisecond}},
	})
}
