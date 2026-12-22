// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"context"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/playback/warm"
	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/search/results"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// fakeLineup is a lineup with a fixed list of search participants that records the outcomes the
// searches report, by source key.
type fakeLineup struct {
	// ctx is the context of the current generation.
	ctx context.Context //nolint:containedctx // The fake hands out the test's context.
	// reports holds the reported outcomes, by source key.
	reports map[string]error
	// conns holds the sources, by key, whose albums and playlists load.
	conns map[string]source.Connection
	// members are the participants.
	members []search.Participant
	// gen is the current generation.
	gen uint64
}

// The fake lineup serves the view.
var _ Lineup = (*fakeLineup)(nil)

// labelLine matches the line that labels the kind of the matches below it, such as ALBUMS 3.
var labelLine = regexp.MustCompile(`^(ARTISTS|ALBUMS|TRACKS|VIDEOS|PLAYLISTS) [0-9,]+$`)

// Generation returns the current generation.
//
// Returns:
//   - context.Context: the generation's context.
//   - uint64: the generation.
func (l *fakeLineup) Generation() (context.Context, uint64) {
	return l.ctx, l.gen
}

// Connection returns the source with key.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - source.Connection: the source.
//   - bool: whether the lineup holds it.
func (l *fakeLineup) Connection(key string) (source.Connection, bool) {
	conn, ok := l.conns[key]

	return conn, ok
}

// Participants returns the fixed participants.
//
// Returns:
//   - []search.Participant: the participants.
func (l *fakeLineup) Participants() []search.Participant {
	return l.members
}

// Report records the outcome of a search made in the current generation.
//
// Parameters:
//   - gen: the generation the search was made in.
//   - key: the source's key.
//   - err: the search's failure, or nil.
func (l *fakeLineup) Report(gen uint64, key string, err error) {
	if gen == l.gen {
		l.reports[key] = err
	}
}

// newState returns a closed Search view over fixed sources, which asks them itself.
//
// Parameters:
//   - t: the test.
//   - members: the sources to search.
//
// Returns:
//   - *State: the view.
func newState(t *testing.T, members []search.Participant) *State {
	t.Helper()

	return newStateWith(t, members, nil)
}

// newStateWith returns a closed Search view over fixed sources, which it searches itself, with the
// player, the check of the tracks that do not play in full, the calls, and the loads rt gives, or
// none for a nil rt.
//
// Parameters:
//   - t: the test.
//   - members: the sources to search.
//   - rt: the runtime, or nil.
//
// Returns:
//   - *State: the view.
func newStateWith(t *testing.T, members []search.Participant, rt *view.Runtime) *State {
	t.Helper()

	if rt == nil {
		rt = &view.Runtime{}
	}

	rt.Ctx = t.Context()

	return New(rt, Deps{
		Lineup: &fakeLineup{
			ctx: t.Context(), reports: map[string]error{}, conns: map[string]source.Connection{}, members: members,
			gen: 1,
		},
		Asker: library.SearchAsker{}, LoadPlaylist: nil,
	})
}

// panelOf returns a Search panel with rows lines inside its border.
//
// Parameters:
//   - rows: how many lines fit inside the border.
//
// Returns:
//   - layout.Rect: the panel.
func panelOf(rows int) layout.Rect {
	return layout.Rect{Col: 0, Row: 0, Width: 80, Height: rows + style.BorderCells}
}

// openAt opens the view in a panel with rows lines inside its border.
//
// Parameters:
//   - s: the view.
//   - rows: how many lines fit inside the border.
func openAt(s *State, rows int) {
	s.Resize(panelOf(rows))
	s.Open()
}

// resumeAt shows the view's results again in a panel with rows lines inside its border.
//
// Parameters:
//   - s: the view.
//   - rows: how many lines fit inside the border.
func resumeAt(s *State, rows int) {
	s.Resize(panelOf(rows))
	s.Resume()
}

// boardState returns the search the 80x24 board shows for "boards". Local answered in 18 ms,
// Jellyfin failed with HTTP 500, Navidrome is still searching, and Plex is out of search. The panel
// is rows lines tall inside, or has no limit for 0.
//
// Parameters:
//   - t: the test.
//   - rows: how many lines fit inside the border, or 0 for no limit.
//
// Returns:
//   - *State: the view.
func boardState(t *testing.T, rows int) *State {
	t.Helper()

	s := newState(t, library.IdleSearchMembers(t))
	s.Resize(panelOf(rows))
	require.NotNil(t, s.setQuery("boards"))
	require.Len(t, s.tick(tickMsg{gen: s.gen}), 3)

	for _, msg := range []answerMsg{
		{key: "local", answer: search.Answer{Results: library.SearchResults(), Took: 18 * time.Millisecond}, gen: s.gen},
		{key: "jellyfin:2", answer: search.Answer{Err: library.ErrHTTP500, Took: 30 * time.Millisecond}, gen: s.gen},
	} {
		s.answer(&msg)
	}

	return s
}

// singleState returns a search scoped to Navidrome, which answered in 41 ms with one artist, three
// albums, and twelve tracks. The panel is rows lines tall inside.
//
// Parameters:
//   - t: the test.
//   - rows: how many lines fit inside the border.
//
// Returns:
//   - *State: the view.
func singleState(t *testing.T, rows int) *State {
	t.Helper()

	board := library.SearchResults()
	found := catalog.Results{
		Artists: []catalog.Artist{{Source: "subsonic:1", Ref: "ar-1", Name: "Boards of Canada", Albums: 9}},
		Albums:  slices.Clone(board.Albums[:3]),
		Tracks:  slices.Clone(board.Tracks[:12]),
	}

	s := newState(t, library.IdleSearchMembers(t))
	s.Resize(panelOf(rows))
	require.NotNil(t, s.setQuery("boards"))

	answers := answersOf(t, s.tick(tickOf(t, s.setScope("subsonic:1"))))
	require.Len(t, answers, 1)

	answers[0].answer = search.Answer{Results: found, Took: 41 * time.Millisecond}
	s.answer(&answers[0])

	return s
}

// tickOf runs a command that delivers a tickMsg and returns the tick.
//
// Parameters:
//   - t: the test.
//   - cmd: the command.
//
// Returns:
//   - tickMsg: the tick.
func tickOf(t *testing.T, cmd tea.Cmd) tickMsg {
	t.Helper()
	require.NotNil(t, cmd)

	msg, ok := cmd().(tickMsg)
	require.True(t, ok, "the command delivers a tick")

	return msg
}

// answersOf runs commands that each deliver an answerMsg and returns the answers.
//
// Parameters:
//   - t: the test.
//   - cmds: the commands.
//
// Returns:
//   - []answerMsg: the answers, in order.
func answersOf(t *testing.T, cmds []tea.Cmd) []answerMsg {
	t.Helper()

	msgs := make([]answerMsg, 0, len(cmds))

	for _, cmd := range cmds {
		msg, ok := cmd().(answerMsg)
		require.True(t, ok, "the command delivers an answer")

		msgs = append(msgs, msg)
	}

	return msgs
}

// statuses returns the status each group's header shows at its right, by the group's source.
//
// It reads the results drawn tall enough for every group, and each status as one of these:
//   - searching, for searching… while the source has not answered.
//   - done, for the time an answer took.
//   - timed out.
//   - failed, for the error a failed search shows.
//   - out, for not in search.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//
// Returns:
//   - map[string]string: each status, by the name of its source.
func statuses(t *testing.T, s *State) map[string]string {
	t.Helper()

	cv := tallResults(t, s)
	rows := strings.Split(cv.Plain(), "\n")
	out := make(map[string]string, len(s.list.Groups()))

	for _, group := range s.list.Groups() {
		at := slices.IndexFunc(rows, func(row string) bool {
			return strings.HasPrefix(strings.TrimSpace(row), group.Source.Name) && strings.Contains(row, style.GlyphRule)
		})
		require.GreaterOrEqual(t, at, 0, "the results show %s's header\n%s", group.Source.Name, cv.Plain())

		shown := strings.TrimSpace(rows[at][strings.LastIndex(rows[at], style.GlyphRule)+len(style.GlyphRule):])

		switch {
		case shown == "searching…":
			out[group.Source.Name] = "searching"
		case shown == "timed out":
			out[group.Source.Name] = "timed out"
		case shown == "not in search":
			out[group.Source.Name] = "out"
		case strings.HasPrefix(shown, "error: "):
			out[group.Source.Name] = "failed"
		case strings.HasSuffix(shown, " ms"), strings.HasSuffix(shown, " s"):
			out[group.Source.Name] = "done"
		default:
			require.Failf(t, "unknown status", "%s's header shows %q", group.Source.Name, shown)
		}
	}

	return out
}

// selected returns the row under the cursor, or the zero row when there is none.
//
// Parameters:
//   - s: the view.
//
// Returns:
//   - results.RowKey: the row's key.
func selected(s *State) results.RowKey {
	row, _ := s.list.Selected()

	return row
}

// selectedKind returns the kind of the match under the cursor, which is artist, album, track, or
// playlist, or "" when the cursor is on no match.
//
// Parameters:
//   - s: the view.
//
// Returns:
//   - string: the kind.
func selectedKind(s *State) string {
	if _, ok := s.list.FocusedArtist(); ok {
		return "artist"
	}

	if _, ok := s.list.FocusedAlbum(); ok {
		return "album"
	}

	if _, ok := s.list.FocusedTrack(); ok {
		return "track"
	}

	if _, ok := s.list.FocusedPlaylist(); ok {
		return "playlist"
	}

	return ""
}

// rowOf returns the result row the drawn results mark for the match at index among the matches
// below the label, such as ALBUMS, in the group of the source with key.
//
// It fails the test when the results show no such row.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//   - key: the Key of the match's source.
//   - label: the label of the match's kind.
//   - index: the match's place among its group's matches of its kind.
//
// Returns:
//   - results.RowKey: the row.
func rowOf(t *testing.T, s *State, key, label string, index int) results.RowKey {
	t.Helper()

	cv := tallResults(t, s)
	rows := strings.Split(cv.Plain(), "\n")

	for _, zone := range cv.Zones() {
		row, ok := zone.Tag.(results.RowZone)
		if !ok || row.Row.Key != key || row.Row.Index != index {
			continue
		}

		if labelAbove(rows, zone.Cells.Row) == label {
			return row.Row
		}
	}

	require.Failf(t, "no row", "the results show no %s %d of %s\n%s", label, index, key, cv.Plain())

	return results.RowKey{}
}

// labelAbove returns the label of the kind the matches below it share, such as ALBUMS, nearest
// above a row of the drawn results.
//
// Parameters:
//   - rows: the drawn results, one line per row.
//   - at: the row.
//
// Returns:
//   - string: the label, or "" when no label is above the row.
func labelAbove(rows []string, at int) string {
	for row := at - 1; row >= 0; row-- {
		if found := labelLine.FindStringSubmatch(strings.TrimSpace(rows[row])); found != nil {
			return found[1]
		}
	}

	return ""
}

// tallResults draws the results of the view tall enough for every row a test's search finds.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//
// Returns:
//   - *canvas.Canvas: the canvas.
func tallResults(t *testing.T, s *State) *canvas.Canvas {
	t.Helper()

	// tall is how many lines the results are drawn in, more than any test's search finds.
	const tall = 500

	pal := designtest.Palette(t)
	area := layout.Rect{Col: 0, Row: 0, Width: panelOf(0).Width, Height: tall}
	cv := canvas.New(area.Width, area.Height, pal.Base)
	s.list.Draw(cv, &area, nil, pal)

	return cv
}

// TestMain points the home and XDG directories at a temporary directory, since the tests that run
// the whole TUI open a session under them.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// TestMembersLive covers the sources a search asks being read from the lineup at each query, in the
// design's order. A source that joins the lineup is searched from the next query on.
func TestMembersLive(t *testing.T) {
	t.Parallel()

	s := newState(t, nil)
	lineup, ok := s.deps.Lineup.(*fakeLineup)
	require.True(t, ok)

	assert.Empty(t, s.members())

	lineup.members = []search.Participant{
		{Searcher: nil, Key: "plex:4", Name: "Plex", InSearch: false},
		{Searcher: nil, Key: "jellyfin:2", Name: "Jellyfin", InSearch: true},
		{Searcher: nil, Key: "local", Name: "Local", InSearch: true},
	}

	keys := make([]string, 0, len(lineup.members))
	for _, member := range s.members() {
		keys = append(keys, member.Key)
	}

	assert.Equal(t, []string{"local", "jellyfin:2", "plex:4"}, keys)
	assert.Equal(t, "plex:4", lineup.members[0].Key, "the lineup's own order stays")
}

// TestShowAndHide covers the view showing and hiding. Open shows it with the input in focus, and
// FocusInput and Resume move the focus. Hide keeps the results, and Close ends the search and a
// find. A nil view never shows.
func TestShowAndHide(t *testing.T) {
	t.Parallel()

	var none *State

	assert.False(t, none.Showing())
	assert.False(t, none.Typing())

	s := newState(t, library.IdleSearchMembers(t))
	assert.False(t, s.Showing())

	s.Find("subsonic:1", catalog.KindAlbums)
	openAt(s, 10)
	assert.True(t, s.Showing())
	assert.True(t, s.Typing())

	require.NotNil(t, s.setQuery("boards"))

	resumeAt(s, 12)
	assert.True(t, s.Showing())
	assert.False(t, s.Typing())

	s.FocusInput()
	assert.True(t, s.Typing())

	s.Hide()
	assert.False(t, s.Showing())
	assert.False(t, s.Typing(), "a hidden view's input has no focus")
	assert.True(t, s.Holds(), "hiding keeps the results")

	s.Close()
	assert.False(t, s.Holds(), "closing ends the search")
	assert.Empty(t, s.list.Scope(), "closing ends the find")
	assert.Equal(t, catalog.KindAll, s.kind)
}

// TestResize covers the results taking the panel's height.
//
// The height sets how far a page down moves. In a panel 15 lines tall, a page down from the artist
// moves 14 rows, to Track 11. In one 5 lines tall, it moves 4 rows, to the first track.
func TestResize(t *testing.T) {
	t.Parallel()

	s := singleState(t, 15)

	s.list.Move(keymap.PageDown)

	track, ok := s.list.FocusedTrack()
	require.True(t, ok)
	assert.Equal(t, "Track 11", track.Title)

	s.Resize(panelOf(5))
	s.list.Move(keymap.Home)
	s.list.Move(keymap.PageDown)

	track, ok = s.list.FocusedTrack()
	require.True(t, ok)
	assert.Equal(t, "Roygbiv", track.Title)
}

// TestWarms covers what the warms follow in the Search view, which shows no playlist's detail:
//   - the track under the cursor.
//   - no row while the cursor is on another kind of match, or with no results.
func TestWarms(t *testing.T) {
	t.Parallel()

	s := boardState(t, 0)
	assert.Equal(t, warm.Shown{}, s.Warms(), "the cursor starts on an artist")

	s.list.Select(rowOf(t, s, source.LocalKey, "TRACKS", 1))

	track, ok := s.list.FocusedTrack()
	require.True(t, ok)
	assert.Equal(t, warm.Shown{
		Row: warm.Target{Source: track.Source, Ref: track.Ref}, Opened: warm.Target{}, First: warm.Target{}, Loaded: false,
	}, s.Warms())

	s.Close()
	assert.Equal(t, warm.Shown{}, s.Warms(), "a closed search warms nothing")
}

// TestGone covers the check of the tracks that do not play in full. Without a check, every track
// plays in full.
func TestGone(t *testing.T) {
	t.Parallel()

	track := catalog.Track{Source: "soundcloud:6", Ref: "t1"}

	assert.False(t, newState(t, nil).gone(&track))

	held := newStateWith(t, nil, &view.Runtime{Gone: func(_, ref string) catalog.Availability {
		if ref == "t1" {
			return catalog.PreviewOnly
		}

		return catalog.Available
	}})

	assert.True(t, held.gone(&track))
	assert.Equal(t, catalog.PreviewOnly, held.availability(&track))
}
