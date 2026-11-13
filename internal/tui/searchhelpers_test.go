// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	tuimocks "github.com/nicholas-fedor/gofi/internal/tui/mocks"
	searchview "github.com/nicholas-fedor/gofi/internal/tui/panel/search"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// searchFakes holds the browser and the searcher of each source a search model lists, by key.
type searchFakes struct {
	// browsers are the sources' browsers.
	browsers map[string]*fakeBrowser
	// searchers are the sources' searchers.
	searchers map[string]*library.Searcher
}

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

// Keys of the servers the search model lists, as the search boards name them.
const (
	// jellyfinKey is the key of the Jellyfin server.
	jellyfinKey = accounts.JellyfinKey
	// navidromeKey is the key of the Navidrome server.
	navidromeKey = library.SearchNavidromeKey
	// plexKey is the key of the Plex server, which is out of search.
	plexKey = library.SearchPlexKey
)

// Limits of the matches of each kind a search asks each source for, as the Search view asks them.
const (
	// allLimit is the most a search of every source asks.
	allLimit = 10
	// scopeLimit is the most a search of one source asks.
	scopeLimit = 50
)

// The fixed lineup serves the Search view.
var _ searchview.Lineup = memberLineup{ctx: nil, members: nil}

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
		start, ok = s.Click(searchview.GroupZone{Key: board.scope})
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

// searchModel builds an 80x24 model over the sources of the search boards, in display order: Local,
// Jellyfin and Navidrome in search, and Plex out of it. Each source lists 30 albums in every order
// a server offers. It finds nothing until a test sets its searcher's reply. The controller mock has
// no expectations.
func searchModel(t *testing.T) (*Model, *tuimocks.MockControls, searchFakes) {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	// entries lists each source with its name and whether it is in search.
	entries := []struct {
		// key is the source's key.
		key string
		// name is the source's display name.
		name string
		// inSearch is whether a search of every source asks it.
		inSearch bool
	}{
		{source.LocalKey, localName, true},
		{jellyfinKey, "Jellyfin", true},
		{navidromeKey, "Navidrome", true},
		{plexKey, "Plex", false},
	}

	fakes := searchFakes{browsers: map[string]*fakeBrowser{}, searchers: map[string]*library.Searcher{}}
	lineup := make([]source.Connection, 0, len(entries))

	for _, entry := range entries {
		browser := listingBrowser(entry.key, 30, 30)
		searcher := &library.Searcher{Reply: library.AnswerWith(0, catalog.Results{}, nil)}

		fakes.browsers[entry.key], fakes.searchers[entry.key] = browser, searcher
		lineup = append(lineup, source.Connection{
			Browser: browser, Searcher: searcher, Err: nil, Sorts: catalog.AlbumSorts(), Key: entry.key,
			Name: entry.name, Kind: "subsonic", Label: "Subsonic", Status: source.StatusUnchecked, InSearch: entry.inSearch,
		})
	}

	ctrl := tuimocks.NewMockControls(t)
	m := newModel(t.Context(), ctrl, &modelOptions{
		Listed: lineup, Log: zerolog.Nop(), Theme: "gofi", Appearance: "dark", Themes: themes,
	})

	drain(t, m, send(m, tea.WindowSizeMsg{Width: 80, Height: 24}))

	return m, ctrl, fakes
}

// focusedTitle returns the name or title of the match under the Search view's cursor: an artist,
// an album or a track.
//
// Parameters:
//   - s: the Search view.
//
// Returns:
//   - string: the name or title, or "" for no such match.
func focusedTitle(s *searchview.State) string {
	if artist, ok := s.FocusedArtist(); ok {
		return artist.Name
	}

	if album, ok := s.FocusedAlbum(); ok {
		return album.Title
	}

	if track, ok := s.FocusedTrack(); ok {
		return track.Title
	}

	return ""
}

// send hands m one message and returns the command it starts, without running it.
func send(m *Model, msg tea.Msg) tea.Cmd {
	_, cmd := m.Update(msg)

	return cmd
}

// typed presses the keys that type text, one rune at a time. It returns the command of the last
// key, which is the debounce of the full text.
func typed(m *Model, text string) tea.Cmd {
	var cmd tea.Cmd

	for _, r := range text {
		cmd = send(m, keyRune(r))
	}

	return cmd
}

// keyCode builds the key press of a key with no text, such as enter or the arrows.
func keyCode(code rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: code}
}

// searched opens the Search view and types query. It waits out the debounce of the last key and
// lands every source's answer.
func searched(t *testing.T, m *Model, query string) {
	t.Helper()

	send(m, keyRune('/'))
	drain(t, m, typed(m, query))
}

// statusOfSource returns the status of the source with key.
func statusOfSource(t *testing.T, m *Model, key string) source.Status {
	t.Helper()

	src, ok := m.follower.ByKey(key)
	require.True(t, ok)

	return src.Status
}

// participants returns every source of the model as a search participant, in display order.
func participants(m *Model) []search.Participant {
	return m.lineup.ForTab(sourcelist.CountAlbums, nil, "").Participants()
}

// headerRow returns the top row of the model's frame as plain text.
func headerRow(m *Model) string {
	return strings.Split(plainFrame(m), "\n")[0]
}
