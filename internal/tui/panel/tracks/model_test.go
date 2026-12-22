// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tracks

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	viewmocks "github.com/nicholas-fedor/gofi/internal/tui/panel/view/mocks"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	sourcemocks "github.com/nicholas-fedor/gofi/internal/source/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/components/list"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// fakeLineup is a lineup the Tracks view lists under, with one of its sources active, which keeps
// the outcome and the track count each source last reported.
type fakeLineup struct {
	// ctx is the current generation's context.
	ctx context.Context //nolint:containedctx // The generation's requests stop together when the next one starts.
	// cancel ends ctx.
	cancel context.CancelFunc
	// reports holds the outcome each source last reported in the current generation.
	reports map[string]error
	// tallies holds the track count each source last reported.
	tallies map[string]int
	// list holds the sources.
	list []source.Connection
	// at is the place of the active source in list.
	at int
	// gen is the current generation.
	gen uint64
}

// failMsg is how the test's call reports a controller call's failure.
type failMsg struct {
	// err is the failure.
	err error
}

// loadedMsg is how the test's load reports loading the tracks a key acts on and handing them to the
// controller.
type loadedMsg struct {
	// loadErr is why the tracks could not be loaded, or nil.
	loadErr error
	// playErr is why the controller refused them, or nil.
	playErr error
	// key is the key of the source the tracks were asked of.
	key string
	// gen is the generation the key was pressed in.
	gen uint64
}

// Board geometry and names the tests share.
const (
	// boardRows is how many rows the Tracks panel of the full layout at 120x36 shows.
	boardRows = 25
	// compactRows is how many rows the Tracks panel of the compact layout at 80x24 shows.
	compactRows = 13
	// localName names the local files.
	localName = "Local"
	// serverName names the Navidrome server the boards list.
	serverName = "Navidrome"
)

// The fake lineup serves the view.
var _ view.Catalog = (*fakeLineup)(nil)

// errTrackLoad is the failure of a page of tracks in the tests.
var errTrackLoad = errors.New("server unreachable")

// Active returns the active source.
//
// Returns:
//   - source.Connection: the source.
//   - bool: whether there is one.
func (l *fakeLineup) Active() (source.Connection, bool) {
	if len(l.list) == 0 {
		return source.Connection{}, false
	}

	return l.list[l.at], true
}

// Choices returns every source with no count.
//
// Returns:
//   - []sourcelist.Choice: the sources, in order.
func (l *fakeLineup) Choices() []sourcelist.Choice {
	choices := make([]sourcelist.Choice, 0, len(l.list))
	for i := range l.list {
		choices = append(choices, sourcelist.Choice{
			Key: l.list[i].Key, Name: l.list[i].Name, Host: "", Count: 0, Status: l.list[i].Status, Counted: false,
		})
	}

	return choices
}

// Bump starts a new generation.
func (l *fakeLineup) Bump() {
	l.refresh()
}

// Generation returns the current generation.
//
// Returns:
//   - context.Context: the generation's context.
//   - uint64: the generation.
func (l *fakeLineup) Generation() (context.Context, uint64) {
	return l.ctx, l.gen
}

// Report keeps the outcome of a call made in the current generation. It drops one from another
// generation or one the generation canceled.
//
// Parameters:
//   - gen: the generation the call was made in.
//   - key: the source's key.
//   - err: the call's failure, or nil.
func (l *fakeLineup) Report(gen uint64, key string, err error) {
	if gen != l.gen || errors.Is(err, context.Canceled) {
		return
	}

	l.reports[key] = err
}

// Tallied keeps a source's track count.
//
// Parameters:
//   - key: the source's key.
//   - total: the tracks it lists.
func (l *fakeLineup) Tallied(key string, total int) {
	l.tallies[key] = total
}

// next makes the next source active in a new generation.
//
// Returns:
//   - bool: whether there was another source to make active.
func (l *fakeLineup) next() bool {
	if len(l.list) < 2 {
		return false
	}

	l.at = (l.at + 1) % len(l.list)
	l.refresh()

	return true
}

// refresh starts a new generation that cancels the requests of the one before it.
func (l *fakeLineup) refresh() {
	l.cancel()
	//nolint:fatcontext // Each generation derives from the test's context, never from the one before it.
	l.ctx, l.cancel = context.WithCancel(context.WithoutCancel(l.ctx))
	l.gen++
}

// trackSource returns a connected source with key and name that browses through browser, and lists
// its tracks when browser does.
//
// Parameters:
//   - key: the source's key.
//   - name: the source's name.
//   - browser: the source's browser.
//
// Returns:
//   - source.Connection: the connection.
func trackSource(key, name string, browser source.Browser) source.Connection {
	lister, _ := browser.(source.TrackBrowser)

	return source.Connection{
		Browser: browser, Tracks: lister, Err: nil, Key: key, Name: name, Status: source.StatusConnected,
	}
}

// listingTracks returns a browser that lists n tracks of the source with key and reports total.
//
// Parameters:
//   - t: the test.
//   - key: the source's key.
//   - n: how many tracks it lists.
//   - total: the total it reports.
//
// Returns:
//   - *library.TracksBrowser: the browser.
func listingTracks(t *testing.T, key string, n, total int) *library.TracksBrowser {
	t.Helper()

	return &library.TracksBrowser{
		Browser: sourcemocks.NewMockBrowser(t), Err: nil, Listing: library.TrackListing(key, n), Queries: nil,
		Total: total,
	}
}

// newTestTracks returns a Tracks view that shows the number of rows asked for, over a lineup of the
// sources passed in.
//
// The first source is active, in generation 1. Its player is a mock with no expectations, and gofi
// keeps no favorites. The view has not been opened, so it lists nothing yet.
//
// Parameters:
//   - t: the test.
//   - rows: how many rows show at once.
//   - srcs: the sources, in order.
//
// Returns:
//   - *State: the view.
//   - *fakeLineup: the lineup.
//   - *viewmocks.MockPlayer: the player.
func newTestTracks(t *testing.T, rows int, srcs ...source.Connection) (
	*State, *fakeLineup, *viewmocks.MockPlayer,
) {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)

	lineup := &fakeLineup{
		ctx: ctx, cancel: cancel, reports: map[string]error{}, tallies: map[string]int{}, list: srcs, at: 0, gen: 1,
	}
	player := viewmocks.NewMockPlayer(t)
	run := t.Context()

	state := New(&view.Runtime{
		Player: player,
		Lineup: lineup,
		Call: func(fn func(ctx context.Context) error) tea.Cmd {
			return func() tea.Msg {
				err := fn(run)
				if err != nil {
					return failMsg{err: err}
				}

				return nil
			}
		},
		Load: func(
			key string, gen uint64, items func(ctx context.Context) ([]queue.Item, error),
			act func(ctx context.Context, items []queue.Item) error,
		) tea.Cmd {
			return func() tea.Msg {
				loaded, err := items(run)
				if err != nil {
					return loadedMsg{loadErr: err, playErr: nil, key: key, gen: gen}
				}

				return loadedMsg{loadErr: nil, playErr: act(run, loaded), key: key, gen: gen}
			}
		},
		Favorites: nil,
		State:     nil,
		Gone:      nil,
	})

	require.Nil(t, state.Resize(rowsPanel(rows)), "a view that is not open asks nothing")

	return state, lineup, player
}

// rowsPanel returns a panel of the full layout's width with room for the track rows asked for
// below the table's header.
//
// Parameters:
//   - rows: how many track rows fit.
//
// Returns:
//   - layout.Rect: the panel.
func rowsPanel(rows int) layout.Rect {
	return layout.Rect{
		Col: 0, Row: 0, Width: layout.FullMinWidth - layout.SidebarWidth,
		Height: rows + style.BorderCells + table.HeaderRows,
	}
}

// lineupOf returns the fake lineup a test view lists under.
//
// Parameters:
//   - state: the view.
//
// Returns:
//   - *fakeLineup: the lineup.
func lineupOf(state *State) *fakeLineup {
	lineup, _ := state.rt.Lineup.(*fakeLineup)

	return lineup
}

// openActive opens a test view on its lineup's active source.
//
// Parameters:
//   - state: the view.
//
// Returns:
//   - tea.Cmd: loads the first page.
func openActive(state *State) tea.Cmd {
	return state.Open()
}

// press hands a key to a test view, which acts on its lineup's active source.
//
// Parameters:
//   - state: the view.
//   - key: the key's name.
//
// Returns:
//   - tea.Cmd: the key's command.
//   - bool: whether the view took the key.
func press(state *State, key string) (tea.Cmd, bool) {
	return state.Key(key, "")
}

// shownTracks returns an open Tracks view with the rows of the 120x36 board and every page the view
// requested loaded. It lists the local files from a browser with as many tracks as asked for, which
// reports the total asked for.
//
// Parameters:
//   - t: the test.
//   - n: how many tracks the browser lists.
//   - total: the total it reports.
//
// Returns:
//   - *State: the view.
//   - *library.TracksBrowser: the browser.
//   - *viewmocks.MockPlayer: the player.
func shownTracks(t *testing.T, n, total int) (*State, *library.TracksBrowser, *viewmocks.MockPlayer) {
	t.Helper()

	browser := listingTracks(t, source.LocalKey, n, total)
	state, _, ctrl := newTestTracks(t, boardRows, trackSource(source.LocalKey, localName, browser))

	landTrackPages(t, state, openActive(state))

	return state, browser, ctrl
}

// landTrackPages runs a command and every command the pages it delivers start, until no command is
// left, unpacking batches. The view takes in each page.
//
// Parameters:
//   - t: the test.
//   - state: the view.
//   - cmd: the first command, or nil.
func landTrackPages(t *testing.T, state *State, cmd tea.Cmd) {
	t.Helper()

	pending := []tea.Cmd{cmd}
	for len(pending) > 0 {
		next := pending[0]
		pending = pending[1:]

		if next == nil {
			continue
		}

		switch msg := next().(type) {
		case tea.BatchMsg:
			pending = append(pending, msg...)
		case pageMsg:
			pending = append(pending, state.land(&msg))
		default:
			require.Failf(t, "unexpected message", "%T", msg)
		}
	}
}

// noFavorite marks no track as a favorite.
//
// Returns:
//   - bool: always false.
func noFavorite(*catalog.Track) bool { return false }

// firstTrackRow returns the text of the first row the Tracks view shows at 120x36.
//
// Parameters:
//   - t: the test.
//   - state: the view.
//
// Returns:
//   - string: the text.
func firstTrackRow(t *testing.T, state *State) string {
	t.Helper()

	rows := rowsOf(state, 0, boardRows, &queue.Item{}, noFavorite, designtest.Palette(t))
	require.NotEmpty(t, rows)

	return rowText(&rows[0])
}

// rowText returns the first cell of a table row and then its note.
//
// Parameters:
//   - row: the row.
//
// Returns:
//   - string: the text.
func rowText(row *table.Row) string {
	var text strings.Builder

	if len(row.Cells) > 0 {
		text.WriteString(row.Cells[0])
	}

	for _, seg := range row.Note {
		text.WriteString(seg.Text)
	}

	return text.String()
}

// TestTrackOpen covers what opening the view requests and lists:
//   - the first page of a source that lists its tracks.
//   - the note of a source whose browser lists none.
//   - the failure of a server that could not be connected.
func TestTrackOpen(t *testing.T) {
	t.Parallel()

	// tests lists the source to open on, the offsets it should be asked for, and the text of the
	// first row.
	tests := []struct {
		name    string
		source  func(t *testing.T) source.Connection
		offsets []int
		want    string
	}{
		{
			name: "lists tracks",
			source: func(t *testing.T) source.Connection {
				t.Helper()

				return trackSource(source.LocalKey, localName, listingTracks(t, source.LocalKey, 250, 250))
			},
			offsets: []int{0},
			want:    "Track 0",
		},
		{
			name: "lists no tracks",
			source: func(t *testing.T) source.Connection {
				t.Helper()

				return trackSource(designtest.ServerKey, serverName, sourcemocks.NewMockBrowser(t))
			},
			want: "no track listing on Navidrome",
		},
		{
			name: "not connected",
			source: func(t *testing.T) source.Connection {
				t.Helper()

				src := trackSource(designtest.ServerKey, serverName, sourcemocks.NewMockBrowser(t))
				src.Err = errTrackLoad

				return src
			},
			want: "× load failed · ctrl+r",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			src := tt.source(t)
			state, _, _ := newTestTracks(t, boardRows, src)

			landTrackPages(t, state, openActive(state))

			if browser, ok := src.Browser.(*library.TracksBrowser); ok {
				assert.Equal(t, tt.offsets, browser.Offsets())
			}

			assert.Equal(t, tt.want, firstTrackRow(t, state))
		})
	}
}

// TestTrackOpenNoSource covers opening the view over a lineup with no source, which lists nothing
// and requests nothing.
func TestTrackOpenNoSource(t *testing.T) {
	t.Parallel()

	state, _, _ := newTestTracks(t, boardRows)

	assert.Nil(t, openActive(state))
	assert.Empty(t, rowsOf(state, 0, boardRows, &queue.Item{}, noFavorite, designtest.Palette(t)))
}

// TestTrackOpenFollows covers opening the view again:
//   - the same source and generation keep the tracks and the cursor without asking again.
//   - a refresh lists the source again from its first track.
//   - a switch lists the new source.
func TestTrackOpenFollows(t *testing.T) {
	t.Parallel()

	browser := listingTracks(t, source.LocalKey, 250, 250)
	other := listingTracks(t, designtest.ServerKey, 10, 10)
	state, lineup, _ := newTestTracks(t, boardRows, trackSource(source.LocalKey, localName, browser), trackSource(designtest.ServerKey, serverName, other))

	landTrackPages(t, state, openActive(state))

	cmd, handled := press(state, "j")
	require.True(t, handled)
	require.Nil(t, cmd)

	assert.Nil(t, openActive(state), "the pages around the cursor have loaded")
	assert.Equal(t, 1, state.list.Cursor())
	assert.Equal(t, []int{0}, browser.Offsets())

	lineup.refresh()
	landTrackPages(t, state, openActive(state))
	assert.Equal(t, 0, state.list.Cursor())
	assert.Equal(t, []int{0, 0}, browser.Offsets())

	require.True(t, lineup.next())
	landTrackPages(t, state, openActive(state))
	assert.Equal(t, serverName, state.source)
	assert.Equal(t, "10", state.list.Count(), "the other source's listing replaces the first")
}

// TestTrackResizeStartsNothing covers a resize asking for nothing before the view opens, and
// nothing for a listing whose generation has ended. A key press in the view lists the new
// active source.
func TestTrackResizeStartsNothing(t *testing.T) {
	t.Parallel()

	browser := listingTracks(t, source.LocalKey, 250, 250)
	other := listingTracks(t, designtest.ServerKey, 10, 10)
	state, lineup, _ := newTestTracks(t, boardRows, trackSource(source.LocalKey, localName, browser), trackSource(designtest.ServerKey, serverName, other))

	assert.Nil(t, state.Resize(rowsPanel(100)))
	assert.Empty(t, browser.Queries)

	landTrackPages(t, state, openActive(state))
	require.True(t, lineup.next())

	assert.Nil(t, state.Resize(rowsPanel(boardRows)))
	assert.Empty(t, other.Queries)

	cmd, handled := press(state, "j")
	require.True(t, handled)
	landTrackPages(t, state, cmd)
	assert.Equal(t, serverName, state.source)
	assert.Equal(t, []int{0}, other.Offsets())
}

// TestTrackCanceledBySwitch covers a page in flight when the source changes, whose request ends
// with the generation and whose canceled page is dropped without a failure row.
func TestTrackCanceledBySwitch(t *testing.T) {
	t.Parallel()

	browser := listingTracks(t, source.LocalKey, 250, 250)
	other := listingTracks(t, designtest.ServerKey, 10, 10)
	state, lineup, _ := newTestTracks(t, boardRows, trackSource(source.LocalKey, localName, browser), trackSource(designtest.ServerKey, serverName, other))

	inFlight := openActive(state)
	require.NotNil(t, inFlight)
	require.True(t, lineup.next())

	msg, ok := inFlight().(pageMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.Err, context.Canceled)
	assert.Nil(t, state.land(&msg))

	require.NotNil(t, openActive(state))
	assert.Equal(t, "◐ loading tracks from Navidrome…", firstTrackRow(t, state))
}

// TestTrackLand covers how the view takes in a page:
//   - pages of an older generation or another source are dropped without a report.
//   - a source answering [errors.ErrUnsupported] shows the note and reports it.
//   - any other failure shows the failure row and is reported.
func TestTrackLand(t *testing.T) {
	t.Parallel()

	page := catalog.Page[catalog.Track]{Items: library.TrackListing(source.LocalKey, 3), Total: 3}
	unsupported := fmt.Errorf("load tracks: %w", errors.ErrUnsupported)

	// tests lists the page the view takes in, the first row it leaves, the outcome reported to
	// the lineup, and whether one is reported.
	tests := []struct {
		report   error
		name     string
		msg      pageMsg
		want     string
		reported bool
	}{
		{
			name: "lands", msg: pageMsg{PageMsg: list.PageMsg[catalog.Track]{Err: nil, Key: source.LocalKey, Page: page, Index: 0, Gen: 1}},
			want: "Track 0", reported: true,
		},
		{
			name: "older generation", msg: pageMsg{PageMsg: list.PageMsg[catalog.Track]{Err: errTrackLoad, Key: source.LocalKey, Page: page, Index: 0, Gen: 0}},
			want: "◐ loading tracks from Local…",
		},
		{
			name: "other source", msg: pageMsg{PageMsg: list.PageMsg[catalog.Track]{Err: errTrackLoad, Key: designtest.ServerKey, Page: page, Index: 0, Gen: 1}},
			want: "◐ loading tracks from Local…",
		},
		{
			name: "unsupported", msg: pageMsg{PageMsg: list.PageMsg[catalog.Track]{Err: unsupported, Key: source.LocalKey, Page: page, Index: 0, Gen: 1}},
			want: "no track listing on Local", reported: true, report: unsupported,
		},
		{
			name: "failed", msg: pageMsg{PageMsg: list.PageMsg[catalog.Track]{Err: errTrackLoad, Key: source.LocalKey, Page: page, Index: 0, Gen: 1}},
			want: "× load failed · ctrl+r", reported: true, report: errTrackLoad,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			src := trackSource(source.LocalKey, localName, listingTracks(t, source.LocalKey, 3, 3))
			state, lineup, _ := newTestTracks(t, boardRows, src)

			require.NotNil(t, openActive(state))
			assert.Nil(t, state.land(&tt.msg))

			report, reported := lineup.reports[source.LocalKey]
			assert.Equal(t, tt.reported, reported)
			assert.Equal(t, tt.report, report)
			assert.Equal(t, tt.want, firstTrackRow(t, state))
		})
	}
}

// TestTrackResize covers a resize keeping the cursor in view and asking for the pages a taller
// list shows.
func TestTrackResize(t *testing.T) {
	t.Parallel()

	state, browser, _ := shownTracks(t, 250, 250)
	for range 4 {
		cmd, _ := press(state, "pgdown")
		landTrackPages(t, state, cmd)
	}

	require.Equal(t, 100, state.list.Cursor())
	assert.Equal(t, 76, state.list.Visible(boardRows).Offset)

	landTrackPages(t, state, state.Resize(rowsPanel(10)))
	assert.Equal(t, 91, state.list.Visible(10).Offset)

	landTrackPages(t, state, state.Resize(rowsPanel(100)))
	assert.Equal(t, []int{0, 100, 200}, browser.Offsets())
}

// TestToggleFavorites covers Favorites only:
//   - turning it on lists the favorites the caller gives, from the top, in place of the source's
//     tracks.
//   - it takes no count from them.
//   - turning it off lists every track again.
//   - a view with no favorites to list offers no toggle.
func TestToggleFavorites(t *testing.T) {
	t.Parallel()

	state, browser, _ := shownTracks(t, 250, 250)
	liked := listingTracks(t, source.LocalKey, 2, 2)
	state.rt.Favorites, state.rt.Articles = liked, catalog.DefaultArticles
	lineup := lineupOf(state)
	toggle := favoritesToggle{state: state}

	require.True(t, toggle.Offered())
	landTrackPages(t, state, toggle.Toggle())
	assert.True(t, toggle.On())
	assert.Equal(t, []int{0}, liked.Offsets())
	assert.Equal(t, "2", state.list.Count())
	assert.Equal(t, map[string]int{source.LocalKey: 250}, lineup.tallies, "the favorites alone are no count")

	landTrackPages(t, state, toggle.Toggle())
	assert.False(t, toggle.On())
	assert.Equal(t, []int{0, 0}, browser.Offsets())

	plain, _, _ := shownTracks(t, 3, 3)
	assert.False(t, favoritesToggle{state: plain}.Offered(), "gofi keeps no favorites")
	assert.Nil(t, favoritesToggle{state: plain}.Toggle())
}

// TestListing covers the listed source, the cursor, the track under it, and the tracks that have
// loaded, as the view tells them to its caller.
func TestListing(t *testing.T) {
	t.Parallel()

	state, browser, _ := shownTracks(t, 3, 3)

	landTrackPages(t, state, pressOf(t, state, "j"))

	assert.Equal(t, localName, state.source)
	assert.Equal(t, 1, state.list.Cursor())

	row, ok := state.Focused()
	require.True(t, ok)
	assert.Equal(t, favorites.KindTrack, row.Kind)
	assert.Equal(t, browser.Listing[1], row.Track)
	assert.Equal(t, browser.Listing, slices.Collect(state.list.All()))
	assert.Equal(t, view.TrackKeys(nil, slices.Values(browser.Listing)), state.Marked(nil))
	assert.Nil(t, state.Art(layout.Rect{}))
	assert.Equal(t, []string{title}, state.Crumbs())

	fresh, _, _ := newTestTracks(t, boardRows)
	assert.Empty(t, fresh.source, "the view lists no source before it opens")

	_, ok = fresh.Focused()
	assert.False(t, ok)
}

// pressOf hands a key the view takes to a test view, with its lineup's active source.
//
// Parameters:
//   - t: the test.
//   - state: the view.
//   - key: the key's name.
//
// Returns:
//   - tea.Cmd: the key's command.
func pressOf(t *testing.T, state *State, key string) tea.Cmd {
	t.Helper()

	cmd, ok := press(state, key)
	require.True(t, ok, "the view takes %s", key)

	return cmd
}

// TestTab covers the Tracks tab, which finds tracks and browses the active source. The sidebar
// counts each source's tracks while it shows.
func TestTab(t *testing.T) {
	t.Parallel()

	assert.Equal(t, view.Tab{
		Title: title, Icon: style.IconTracks, Find: catalog.KindTracks, Count: sourcelist.CountTracks,
		Number: view.TabTracks, Finds: true, Browses: true,
	}, Tab())
}

// TestRenew covers the source's listing changing behind the view.
//
// The view lists it again in place. The cursor follows its track to the row the track moved to, and
// stays where it is when the track is gone. A listing that starts over for another reason starts
// from the top.
func TestRenew(t *testing.T) {
	t.Parallel()

	state, browser, _ := shownTracks(t, 30, 30)

	for range 5 {
		_, ok := press(state, "j")
		require.True(t, ok)
	}

	held, ok := state.list.Focused()
	require.True(t, ok)

	added := catalog.Track{Source: source.LocalKey, Ref: "new", Title: "A New Track"}
	browser.Listing, browser.Total = append([]catalog.Track{added}, browser.Listing...), 31

	lineupOf(state).Bump()

	cmd, ok := state.Update(view.ListingMsg{Why: view.Rescanned})
	require.True(t, ok)
	assert.Nil(t, cmd, "the rows load as the view opens")

	landTrackPages(t, state, openActive(state))

	back, ok := state.list.Focused()
	require.True(t, ok)
	assert.Equal(t, 6, state.list.Cursor(), "the cursor follows its track a row down")
	assert.Equal(t, held.Ref, back.Ref)
	assert.Equal(t, "31", state.list.Count())

	browser.Listing, browser.Total = append(browser.Listing[:6:6], browser.Listing[7:]...), 30

	lineupOf(state).Bump()

	_, ok = state.Update(view.ListingMsg{Why: view.Rescanned})
	require.True(t, ok)
	landTrackPages(t, state, openActive(state))
	assert.Equal(t, 6, state.list.Cursor(), "a track that is gone leaves the cursor on its row")
	assert.False(t, state.list.Holding())

	lineupOf(state).Bump()

	_, ok = state.Update(view.ListingMsg{Why: view.Refreshed})
	require.True(t, ok)
	landTrackPages(t, state, openActive(state))
	assert.Zero(t, state.list.Cursor(), "a refresh lists from the top")
}

// TestRenewTakesNewOrders covers a source that lists in more orders than before as its listing
// changes behind the view.
//
// The sort menu offers them, and the cursor keeps its place while the order in use stays. An order
// chosen before the source offered it comes into use, and its listing starts from the top.
func TestRenewTakesNewOrders(t *testing.T) {
	t.Parallel()

	files := listingTracks(t, "server:1", 30, 30)
	state, lineup, _ := newTestTracks(t, boardRows, trackSource("server:1", "Attic", files))

	landTrackPages(t, state, openActive(state))

	for range 5 {
		_, ok := press(state, "j")
		require.True(t, ok)
	}

	require.Equal(t, []catalog.TrackSort{catalog.TrackArtist}, state.order.Menu())

	lineup.list[0].TrackSorts = catalog.TrackSorts()
	lineup.Bump()

	_, ok := state.Update(view.ListingMsg{Why: view.Rescanned})
	require.True(t, ok)
	landTrackPages(t, state, openActive(state))
	assert.Equal(t, catalog.TrackSorts(), state.order.Menu())
	assert.Equal(t, 5, state.list.Cursor(), "the same order keeps the cursor on its track")

	// The title order was chosen on a source that lists in it, and this one did not until now.
	lineup.list[0].TrackSorts = nil
	lineup.Bump()
	landTrackPages(t, state, openActive(state))
	state.order.Set(catalog.TrackTitle)

	_, ok = press(state, "j")
	require.True(t, ok)
	require.Equal(t, catalog.TrackArtist, state.order.InUse())

	lineup.list[0].TrackSorts = catalog.TrackSorts()
	lineup.Bump()

	_, ok = state.Update(view.ListingMsg{Why: view.Rescanned})
	require.True(t, ok)
	landTrackPages(t, state, openActive(state))
	assert.Equal(t, catalog.TrackTitle, state.order.InUse())
	assert.Zero(t, state.list.Cursor(), "another order lists from the top")
	assert.Equal(t, catalog.TrackTitle, files.Queries[len(files.Queries)-1].Sort)
}

// TestRenewElsewhere covers a listing that changed while the view lists another source or none,
// which starts over as it opens.
func TestRenewElsewhere(t *testing.T) {
	t.Parallel()

	files := listingTracks(t, source.LocalKey, 30, 30)
	state, lineup, _ := newTestTracks(t, boardRows, trackSource(source.LocalKey, localName, files))

	_, ok := state.Update(view.ListingMsg{Why: view.Rescanned})
	require.True(t, ok)
	assert.False(t, state.list.Lists(), "a view that never opened lists nothing")

	landTrackPages(t, state, openActive(state))
	_, ok = press(state, "j")
	require.True(t, ok)

	lineup.list = nil
	lineup.Bump()

	_, ok = state.Update(view.ListingMsg{Why: view.Rescanned})
	require.True(t, ok)
	assert.Equal(t, uint64(1), state.list.Gen(), "no active source leaves the listing as it was")
}
