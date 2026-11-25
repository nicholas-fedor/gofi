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
	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	searchview "github.com/nicholas-fedor/gofi/internal/tui/panel/search"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/search/results"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// memberLineup is a lineup that holds a fixed list of search participants and keeps no
// statuses.
type memberLineup struct {
	// ctx is the context of its one generation.
	ctx context.Context //nolint:containedctx // The fake hands out the test's context.
	// members are the participants.
	members []search.Participant
}

// searchBoard is a search a design board shows: its sources, the answers they give and the ones
// still searching, the find or the one source it is scoped to, and its query.
type searchBoard struct {
	// gone reports the tracks that do not play in full, or is nil.
	gone func(key, ref string) catalog.Availability
	// asker scripts the answers. Every source the search asks has a scripted answer or time, or
	// is pending.
	asker library.SearchAsker
	// query is the search text.
	query string
	// scope is the Key of the one source the search is scoped to after the query is typed, or ""
	// for every source in search.
	scope string
	// findScope is the Key of the source a find asks before the query is typed, or "" for no
	// find.
	findScope string
	// members are the sources a search can ask.
	members []search.Participant
	// rows is how many lines fit inside the panel.
	rows int
	// findKind is the kind of match the find asks for.
	findKind catalog.Kind
}

// Keys of the servers the search boards ask, as the boards name them.
const (
	// jellyfinKey is the key of the Jellyfin server.
	jellyfinKey = accounts.JellyfinKey
	// navidromeKey is the key of the Navidrome server.
	navidromeKey = library.SearchNavidromeKey
)

// The fixed lineup serves the Search view.
var _ searchview.Lineup = memberLineup{ctx: nil, members: nil}

// scopeLimit is the most matches of each kind a search of one source asks, as the Search view
// asks them.
const scopeLimit = 50

// Generation returns the one generation, which the reports carry.
//
// Returns:
//   - context.Context: the test's context.
//   - uint64: 0.
func (l memberLineup) Generation() (context.Context, uint64) {
	return l.ctx, 0
}

// Participants returns the fixed participants.
//
// Returns:
//   - []search.Participant: the participants.
func (l memberLineup) Participants() []search.Participant {
	return l.members
}

// Report drops the outcome of a search, as a fixed lineup keeps no statuses.
func (memberLineup) Report(uint64, string, error) {}

// Connection returns no source, as a fixed lineup lists none to load from.
//
// Returns:
//   - source.Connection: the zero connection.
//   - bool: false.
func (memberLineup) Connection(string) (source.Connection, bool) {
	return source.Connection{}, false
}

// searchRows returns how many lines of results fit inside the Search view's panel, which takes
// the main panel's place.
//
// Parameters:
//   - height: the window height.
//
// Returns:
//   - int: the number of lines.
func searchRows(height int) int {
	return layout.PanelHeight(height) - style.BorderCells
}

// openSearchAt opens the Search view in a panel with rows lines inside its border.
//
// Parameters:
//   - s: the view.
//   - rows: the lines inside the panel's border.
func openSearchAt(s *searchview.State, rows int) {
	s.Resize(layout.Rect{Col: 0, Row: 0, Width: 0, Height: rows + style.BorderCells})
	s.Open()
}

// boardSearch returns the Search view showing a board's search with the input in focus. It starts
// the board's find and types the query. It scopes the search to the board's source. Then it lands
// every answer but the pending ones, after the debounce or at once for a scope.
//
// Parameters:
//   - t: the test.
//   - board: the search.
//
// Returns:
//   - *searchview.State: the view.
func boardSearch(t *testing.T, board *searchBoard) *searchview.State {
	t.Helper()

	s := newBoardSearch(t, board.members, board.asker, board.gone)

	if board.findScope != "" {
		s.Find(board.findScope, board.findKind)
	}

	openSearchAt(s, board.rows)

	start, ok := s.Paste(board.query)
	require.True(t, ok, "the input takes the query")

	if board.scope != "" {
		start, ok = s.Click(results.GroupZone{Key: board.scope})
		require.True(t, ok)
	}

	landSearch(t, s, start, len(board.asker.Answers)+len(board.asker.Took))

	return s
}

// newBoardSearch returns a closed Search view over fixed sources, with scripted answers.
//
// Parameters:
//   - t: the test.
//   - members: the sources a search can ask.
//   - asker: scripts the answers.
//   - gone: reports the tracks that do not play in full, or is nil.
//
// Returns:
//   - *searchview.State: the view.
func newBoardSearch(
	t *testing.T, members []search.Participant, asker library.SearchAsker, gone func(key, ref string) catalog.Availability,
) *searchview.State {
	t.Helper()

	return searchview.New(&panelview.Runtime{
		Ctx: t.Context(), Run: nil, Player: nil, Lineup: nil, Favorites: nil, Call: nil, Load: nil, State: nil,
		Gone: gone, Now: nil,
	}, searchview.Deps{Lineup: memberLineup{ctx: t.Context(), members: members}, Asker: asker, LoadPlaylist: nil})
}

// shownSearch returns a Search view that shows with its input in focus, over sources that find
// nothing. The view holds no query.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *searchview.State: the view.
func shownSearch(t *testing.T) *searchview.State {
	t.Helper()

	s := newBoardSearch(t, nil, library.SearchAsker{}, nil)
	openSearchAt(s, 0)

	return s
}

// landSearch runs the command that starts a search and lands the first want answers. The asks
// run at once, each on its own goroutine, so a pending source's ask waits for its context to end
// without holding up the rest.
//
// Parameters:
//   - t: the test.
//   - s: the Search view.
//   - start: the debounce of the query or the start of a scope.
//   - want: how many answers to land.
func landSearch(t *testing.T, s *searchview.State, start tea.Cmd, want int) {
	t.Helper()
	require.NotNil(t, start)

	asks, ok := s.Update(start())
	require.True(t, ok, "the command starts the search")
	require.NotNil(t, asks)

	// The buffer holds an answer for every source of the boards, so a pending ask that ends with
	// the test never blocks.
	answers := make(chan tea.Msg, 8)

	var run func(cmd tea.Cmd)

	run = func(cmd tea.Cmd) {
		go func() {
			msg := cmd()
			if batch, isBatch := msg.(tea.BatchMsg); isBatch {
				for _, each := range batch {
					run(each)
				}

				return
			}

			answers <- msg
		}()
	}

	run(asks)

	for range want {
		_, ok := s.Update(<-answers)
		require.True(t, ok, "the view takes the answer")
	}
}

// compactSearchState returns the search the 80x24 board shows for "boards":
//   - Local answered in 18 ms.
//   - Jellyfin failed with HTTP 500.
//   - Navidrome is still searching.
//   - Plex is out of search.
//
// Parameters:
//   - t: the test.
//   - rows: the lines inside the panel.
//
// Returns:
//   - *searchview.State: the search, with the input in focus.
func compactSearchState(t *testing.T, rows int) *searchview.State {
	t.Helper()

	return boardSearch(t, &searchBoard{
		members: library.IdleSearchMembers(t), query: "boards", rows: rows,
		asker: library.SearchAsker{
			Answers: map[string]search.Answer{
				source.LocalKey: {Results: library.SearchResults(), Took: 18 * time.Millisecond},
				jellyfinKey:     {Err: library.ErrHTTP500, Took: 30 * time.Millisecond},
			},
			Pending: []string{navidromeKey},
		},
	})
}

// wideSearchState returns the search the 120x36 board shows for "boards":
//   - Local answered in 18 ms.
//   - Jellyfin is still searching.
//   - Navidrome timed out.
//   - Plex is out of search.
//
// Parameters:
//   - t: the test.
//   - rows: the lines inside the panel.
//
// Returns:
//   - *searchview.State: the search, with the input in focus.
func wideSearchState(t *testing.T, rows int) *searchview.State {
	t.Helper()

	return boardSearch(t, &searchBoard{
		members: library.IdleSearchMembers(t), query: "boards", rows: rows,
		asker: library.SearchAsker{
			Answers: map[string]search.Answer{
				source.LocalKey: {Results: library.SearchResults(), Took: 18 * time.Millisecond},
				navidromeKey:    {Err: search.ErrTimedOut, Took: 5 * time.Second},
			},
			Pending: []string{jellyfinKey},
		},
	})
}

// markSearchBoard marks the favorites of the 120x36 Search board: the albums Music Has the
// Right to Children and Tomorrow’s Harvest, and the tracks Roygbiv and Music Is Math.
//
// Parameters:
//   - vw: the state to set up, which shows the board's search.
func markSearchBoard(vw *boardState) {
	for album := range vw.search.Albums() {
		if slices.Contains([]string{"Music Has the Right to Children", "Tomorrow’s Harvest"}, album.Title) {
			vw.marks.Set(favorites.AlbumKey(&album), true)
		}
	}

	for track := range vw.search.Tracks() {
		if slices.Contains([]string{"Roygbiv", "Music Is Math"}, track.Title) {
			vw.marks.Set(favorites.TrackKey(track.Source, track.Ref), true)
		}
	}
}

// scopedBoardState returns the search the 120x36 single-source board shows for "boards", scoped to
// Navidrome. Navidrome answered in 41 ms with one artist, nine albums and 50 tracks, the most a
// search of one source asks it for. The panel is rows lines tall inside.
func scopedBoardState(t *testing.T, rows int) *searchview.State {
	t.Helper()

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

	for len(found.Tracks) < scopeLimit {
		found.Tracks = append(found.Tracks, board.Tracks[len(found.Tracks)%len(board.Tracks)])
	}

	return boardSearch(t, &searchBoard{
		members: library.IdleSearchMembers(t), query: "boards", scope: navidromeKey, rows: rows,
		asker: library.SearchAsker{
			Answers: map[string]search.Answer{navidromeKey: {Results: found, Took: 41 * time.Millisecond}},
		},
	})
}
