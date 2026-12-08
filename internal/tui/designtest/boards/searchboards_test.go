// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"context"
	"slices"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/source"
	sourcemocks "github.com/nicholas-fedor/gofi/internal/source/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// reply is the function a fake source runs for a search.
//
// Parameters:
//   - ctx: ends the search.
//
// Returns:
//   - catalog.Results: the matches.
//   - error: the failure, or nil.
type reply func(ctx context.Context) (catalog.Results, error)

// timesOut is the reply of a server that did not answer within its timeout, as the boards' timed out
// Navidrome shows.
//
// Parameters:
//   - ctx: bounds the reply.
//
// Returns:
//   - catalog.Results: no matches.
//   - error: the timed-out search's error.
func timesOut(ctx context.Context) (catalog.Results, error) {
	return catalog.Results{}, library.TimedOut(ctx).Err
}

// searchBoards returns how the rig builds the Search boards and the find board, each searching
// "boards" or finding "blue" as a user types it:
//   - the 80x24 board. Local answered in 18 ms, and Jellyfin failed with HTTP 500. Navidrome is
//     still searching, and Plex is out of search.
//   - the 120x36 board. Local answered in 18 ms, and Jellyfin is still searching. Navidrome timed
//     out, and Plex is out of search. Two of Local's albums and two of its tracks are favorites.
//   - the 120x36 single-source board, with the search scoped to Navidrome, which answered in 41 ms.
//   - the find board, with the Local albums that match "blue" in place of the Albums board.
//
// The Search boards highlight the first album, one row below the artist, with the results in
// focus.
//
// Parameters:
//   - board: the board's name.
//
// Returns:
//   - boardBuild: the build, or nil.
//   - bool: whether board is one of them.
func searchBoards(board string) (boardBuild, bool) {
	local := library.AnswerWith(18*time.Millisecond, library.SearchResults(), nil)

	switch board {
	case "search-80x24":
		return searchingBoard(local, library.AnswerWith(30*time.Millisecond, catalog.Results{}, library.ErrHTTP500),
			library.Hangs), true
	case "search-120x36":
		return searchingBoard(local, library.Hangs,
			timesOut), true
	case "search-120x36-single-source":
		return scopedSearchBoard, true
	case "albums-120x36-filter":
		return findBoard, true
	default:
		return nil, false
	}
}

// searchingBoard returns the build of a board that searches every source in search for "boards".
//
// The local files, Jellyfin and Navidrome reply as given, and Plex is out of search. The answer of
// each source that replies is delivered to the TUI, and one that hangs is still searching.
//
// Parameters:
//   - local: the local files' reply.
//   - jellyfin: Jellyfin's reply.
//   - navidrome: Navidrome's reply.
//
// Returns:
//   - boardBuild: the build.
func searchingBoard(local, jellyfin, navidrome reply) boardBuild {
	return func(t *testing.T, board string, width, height int) *rig.Rig {
		t.Helper()

		cfg := designConfig(t, searchSources(t, local, jellyfin, navidrome))
		if board == "search-120x36" {
			favorSearchBoard(t, cfg.Favorites)
		}

		r := openBoard(t, board, width, height, cfg)
		countServer(r)
		r.Press(keymap.Search)

		// The debounce of the last key ends, and the search asks every source in search.
		asks := r.Update(r.Type("boards")())
		landAnswers(t, r, asks, 2)
		r.Press(keymap.Down, keymap.Down)

		return r
	}
}

// scopedSearchBoard builds the single-source board, with "boards" scoped to Navidrome by a click on
// its group before the debounce ends.
//
// Navidrome answered in 41 ms with one artist, nine albums and 50 tracks, the most a search of one
// source requests.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func scopedSearchBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	nothing := library.AnswerWith(0, catalog.Results{}, nil)
	navidrome := library.AnswerWith(41*time.Millisecond, scopedResults(), nil)

	r := openBoard(t, board, width, height, designConfig(t, searchSources(t, nothing, nothing, navidrome)))
	countServer(r)
	r.Press(keymap.Search)

	debounce := r.Type("boards")

	r.Click(r.Cell("Navidrome ─"))
	// The debounce ends after the scope's search started, which drops it.
	r.Run(debounce)
	r.Press(keymap.Down, keymap.Down)

	return r
}

// findBoard builds the filter board, with the find of the Local albums for "blue" in the Albums
// board's place and Moon Safari highlighted under it.
//
// Local answers in 18 ms with an artist, two albums and a track. The find keeps the albums, Blue
// Lines and Kind of Blue.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func findBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	found := catalog.Results{
		Artists: []catalog.Artist{{Source: source.LocalKey, Ref: "Blue", Name: "Blue", Albums: 1}},
		Albums: []catalog.Album{
			{Source: source.LocalKey, Ref: "Massive Attack\x1fBlue Lines", Title: "Blue Lines", Artist: "Massive Attack", Year: 1991},
			{Source: source.LocalKey, Ref: "Miles Davis\x1fKind of Blue", Title: "Kind of Blue", Artist: "Miles Davis", Year: 1959},
		},
		Tracks: []catalog.Track{{Source: source.LocalKey, Ref: "/music/blue.flac", Title: "Blue", Duration: designtest.MinSec(3, 0)}},
	}

	srcs := designSources()
	srcs[0].Searcher = &library.Searcher{Reply: library.AnswerWith(18*time.Millisecond, found, nil)}

	r := openBoard(t, board, width, height, designConfig(t, srcs))
	countServer(r)
	r.Press(keymap.Down, keymap.Down, keymap.Find)
	r.Run(r.Type("blue"))

	return r
}

// searchSources returns the design boards' sources as the search boards search them.
//
// The local files, Jellyfin and Navidrome give their replies. Plex is out of search and fails the
// test if it is asked.
//
// Parameters:
//   - t: the test.
//   - local: the local files' reply.
//   - jellyfin: Jellyfin's reply.
//   - navidrome: Navidrome's reply.
//
// Returns:
//   - []source.Connection: the sources.
func searchSources(t *testing.T, local, jellyfin, navidrome reply) []source.Connection {
	t.Helper()

	srcs := designSources()
	for i, answer := range []reply{local, jellyfin, navidrome} {
		srcs[i].Searcher = &library.Searcher{Reply: answer}
	}

	srcs[3].Searcher, srcs[3].InSearch = sourcemocks.NewMockSearcher(t), false

	return srcs
}

// scopedResults returns the one artist, nine albums and 50 tracks that Navidrome finds for "boards"
// on the single-source board.
//
// Returns:
//   - catalog.Results: the matches.
func scopedResults() catalog.Results {
	board := library.SearchResults()
	found := catalog.Results{
		Artists: []catalog.Artist{{Source: "subsonic:1", Ref: "ar-1", Name: "Boards of Canada", Albums: 9}},
		Albums:  slices.Clone(board.Albums),
		Tracks:  slices.Clone(board.Tracks[:10]),
	}

	for _, album := range []catalog.Album{
		{Title: "Twoism", Year: 1995}, {Title: "Hi Scores", Year: 1996}, {Title: "Peel Session", Year: 1999},
	} {
		album.Source, album.Ref, album.Artist = "subsonic:1", album.Title, "Boards of Canada"
		found.Albums = append(found.Albums, album)
	}

	found.Tracks = append(found.Tracks, catalog.Track{
		Source: "subsonic:1", Ref: "tr-11", Title: "Turquoise Hexagon Sun", Artist: "Boards of Canada",
		Album: "Hi Scores", Duration: designtest.MinSec(5, 7),
	})

	for len(found.Tracks) < search.Limit("one source") {
		found.Tracks = append(found.Tracks, board.Tracks[len(found.Tracks)%len(board.Tracks)])
	}

	return found
}

// favorSearchBoard keeps the favorites of the 120x36 Search board.
//
// They are the albums Music Has the Right to Children and Tomorrow’s Harvest, and the tracks
// Roygbiv and Music Is Math.
//
// Parameters:
//   - t: the test.
//   - favs: the favorites library.
func favorSearchBoard(t *testing.T, favs *favorites.Library) {
	t.Helper()

	found := library.SearchResults()

	for _, album := range found.Albums {
		if slices.Contains([]string{"Music Has the Right to Children", "Tomorrow’s Harvest"}, album.Title) {
			fav := favorites.FromAlbum(&album)
			_, err := favs.Toggle(t.Context(), []favorites.Favorite{fav})
			require.NoError(t, err)
		}
	}

	for _, track := range found.Tracks {
		if slices.Contains([]string{"Roygbiv", "Music Is Math"}, track.Title) {
			item := queue.ItemOf(track)
			fav, err := favorites.Resolve(t.Context(), nil, nil, &favorites.Subject{Play: &item})
			require.NoError(t, err)

			_, err = favs.Toggle(t.Context(), []favorites.Favorite{fav})
			require.NoError(t, err)
		}
	}
}

// landAnswers runs the asks of a search, each on its own goroutine, and hands the TUI as many of
// the first answers as the count passed in.
//
// It runs every command each answer starts. An ask still waiting after those answers keeps
// waiting, as a source still searching does, and the TUI does not receive its answer.
//
// Parameters:
//   - t: the test.
//   - r: the TUI.
//   - asks: the command that searches the sources.
//   - want: how many answers to land.
func landAnswers(t *testing.T, r *rig.Rig, asks tea.Cmd, want int) {
	t.Helper()
	require.NotNil(t, asks)

	// The buffer has room for an answer from every source of the boards, so an ask that ends with
	// the test never blocks.
	answers := make(chan tea.Msg, 8)

	var run func(cmd tea.Cmd)

	run = func(cmd tea.Cmd) {
		go func() {
			msg := cmd()
			if batch, isBatch := msg.(tea.BatchMsg); isBatch {
				for _, each := range batch {
					if each != nil {
						run(each)
					}
				}

				return
			}

			answers <- msg
		}()
	}

	run(asks)

	for range want {
		r.Send(<-answers)
	}
}
