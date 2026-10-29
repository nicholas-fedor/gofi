// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tracks

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	sourcemocks "github.com/nicholas-fedor/gofi/internal/source/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/tracks/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/list"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// fakeLineup is a lineup the Tracks view lists under: one of its sources is active, and it
// keeps the outcome and the track count each source last reported.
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
	list []Source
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

// loadedMsg is how the test's load reports loading the tracks a key acts on and handing them to
// the controller, as the caller's load does.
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
var _ view.CountingLineup = (*fakeLineup)(nil)

// errTrackLoad is the failure of a page of tracks in the tests.
var errTrackLoad = errors.New("server unreachable")

// Generation returns the current generation.
//
// Returns:
//   - context.Context: the generation's context.
//   - uint64: the generation.
func (l *fakeLineup) Generation() (context.Context, uint64) {
	return l.ctx, l.gen
}

// Report keeps the outcome of a call made in the current generation, as the lineup keeps a
// status. It drops one from another generation or one the generation canceled.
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

// active returns the active source.
//
// Returns:
//   - *Source: the source, or nil when there is none.
func (l *fakeLineup) active() *Source {
	if len(l.list) == 0 {
		return nil
	}

	return &l.list[l.at]
}

// next makes the next source active in a new generation, as ] does.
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

// refresh starts a new generation, as ctrl+r does, which cancels the requests of the one before
// it.
func (l *fakeLineup) refresh() {
	l.cancel()
	//nolint:fatcontext // Each generation derives from the test's context, never from the one before it.
	l.ctx, l.cancel = context.WithCancel(context.WithoutCancel(l.ctx))
	l.gen++
}

// trackSource returns a connected source with key and name that browses through browser, and
// lists its tracks when browser does.
func trackSource(key, name string, browser source.Browser) Source {
	lister, _ := browser.(source.TrackBrowser)

	return Source{Browser: browser, Tracks: lister, Err: nil, Key: key, Name: name}
}

// listingTracks returns a browser that lists n tracks of the source with key and reports total.
func listingTracks(t *testing.T, key string, n, total int) *designtest.TracksBrowser {
	t.Helper()

	return &designtest.TracksBrowser{
		Browser: sourcemocks.NewMockBrowser(t), Err: nil, Listing: designtest.TrackListing(key, n), Queries: nil,
		Total: total,
	}
}

// newTestTracks returns a Tracks view with rows visible rows over a lineup of srcs, with
// the first active, in generation 1. It logs to logs and drives a controller mock with no
// expectations. The view has not been opened, so it lists nothing yet.
func newTestTracks(t *testing.T, rows int, logs *bytes.Buffer, srcs ...Source) (
	*State, *fakeLineup, *mocks.MockControls,
) {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)

	log := zerolog.New(logs)
	lineup := &fakeLineup{
		ctx: ctx, cancel: cancel, reports: map[string]error{}, tallies: map[string]int{}, list: srcs, at: 0, gen: 1,
	}
	ctrl := mocks.NewMockControls(t)
	run := t.Context()

	state := New(Deps{
		Lineup:    lineup,
		Active:    lineup.active,
		Ctrl:      ctrl,
		Favorites: nil,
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
			key string, gen uint64, items func(ctx context.Context) ([]playback.Item, error),
			act func(ctx context.Context, items []playback.Item) error,
		) tea.Cmd {
			return func() tea.Msg {
				loaded, err := items(run)
				if err != nil {
					return loadedMsg{loadErr: err, playErr: nil, key: key, gen: gen}
				}

				return loadedMsg{loadErr: nil, playErr: act(run, loaded), key: key, gen: gen}
			}
		},
		Log: &log,
	})

	require.Nil(t, state.Resize(rows), "a view that is not open asks nothing")

	return state, lineup, ctrl
}

// lineupOf returns the fake lineup a test view lists under.
func lineupOf(state *State) *fakeLineup {
	lineup, _ := state.deps.Lineup.(*fakeLineup)

	return lineup
}

// openActive opens a test view on its lineup's active source, as the caller does.
func openActive(state *State) tea.Cmd {
	return state.Open(lineupOf(state).active())
}

// press hands a key to a test view, which acts on its lineup's active source.
func press(state *State, key string) (tea.Cmd, bool) {
	return state.Key(key)
}

// shownTracks returns an open Tracks view with the rows of the 120x36 board that lists the
// local files from a browser of n tracks reporting total, with every page it asks for landed.
func shownTracks(t *testing.T, n, total int) (*State, *designtest.TracksBrowser, *mocks.MockControls) {
	t.Helper()

	browser := listingTracks(t, source.LocalKey, n, total)
	state, _, ctrl := newTestTracks(t, boardRows, &bytes.Buffer{}, trackSource(source.LocalKey, localName, browser))

	landTrackPages(t, state, openActive(state))

	return state, browser, ctrl
}

// landTrackPages runs cmd and every command the pages it delivers start, until no command is
// left. It lands each page in state. It unpacks batches, as the program would.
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
func noFavorite(*media.Track) bool { return false }

// firstTrackRow returns the text of the first row the Tracks view shows at 120x36.
func firstTrackRow(t *testing.T, state *State) string {
	t.Helper()

	rows := rowsOf(state, 0, boardRows, &playback.Item{}, noFavorite, designtest.Palette(t))
	require.NotEmpty(t, rows)

	return rowText(&rows[0])
}

// rowText returns the text of a table row: its first cell, then its note.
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

// TestTrackOpen covers what opening the view asks for and lists:
//   - the first page of a source that lists its tracks.
//   - the note of a source whose browser lists none.
//   - the failure of a server that could not be connected, which asks nothing.
func TestTrackOpen(t *testing.T) {
	t.Parallel()

	// tests lists the source to open on, the offsets it should be asked for and the text of the
	// first row.
	tests := []struct {
		name    string
		source  func(t *testing.T) Source
		offsets []int
		want    string
	}{
		{
			name: "lists tracks",
			source: func(t *testing.T) Source {
				t.Helper()

				return trackSource(source.LocalKey, localName, listingTracks(t, source.LocalKey, 250, 250))
			},
			offsets: []int{0},
			want:    "Track 0",
		},
		{
			name: "lists no tracks",
			source: func(t *testing.T) Source {
				t.Helper()

				return trackSource(designtest.ServerKey, serverName, sourcemocks.NewMockBrowser(t))
			},
			want: "no track listing on Navidrome",
		},
		{
			name: "not connected",
			source: func(t *testing.T) Source {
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
			state, _, _ := newTestTracks(t, boardRows, &bytes.Buffer{}, src)

			landTrackPages(t, state, openActive(state))

			if browser, ok := src.Browser.(*designtest.TracksBrowser); ok {
				assert.Equal(t, tt.offsets, browser.Offsets())
			}

			assert.Equal(t, tt.want, firstTrackRow(t, state))
		})
	}
}

// TestTrackOpenNoSource covers opening the view over a lineup that holds no source, which
// lists nothing and asks nothing.
func TestTrackOpenNoSource(t *testing.T) {
	t.Parallel()

	state, _, _ := newTestTracks(t, boardRows, &bytes.Buffer{})

	assert.Nil(t, openActive(state))
	assert.Empty(t, rowsOf(state, 0, boardRows, &playback.Item{}, noFavorite, designtest.Palette(t)))
}

// TestTrackOpenFollows covers opening the view again:
//   - the same source and generation keep the tracks and the cursor without asking again.
//   - a refresh lists the source again from its first track.
//   - a switch lists the new source.
func TestTrackOpenFollows(t *testing.T) {
	t.Parallel()

	browser := listingTracks(t, source.LocalKey, 250, 250)
	other := listingTracks(t, designtest.ServerKey, 10, 10)
	state, lineup, _ := newTestTracks(t, boardRows, &bytes.Buffer{},
		trackSource(source.LocalKey, localName, browser), trackSource(designtest.ServerKey, serverName, other))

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
	state, lineup, _ := newTestTracks(t, boardRows, &bytes.Buffer{},
		trackSource(source.LocalKey, localName, browser), trackSource(designtest.ServerKey, serverName, other))

	assert.Nil(t, state.Resize(100))
	assert.Empty(t, browser.Queries)

	landTrackPages(t, state, openActive(state))
	require.True(t, lineup.next())

	assert.Nil(t, state.Resize(boardRows))
	assert.Empty(t, other.Queries)

	cmd, handled := press(state, "j")
	require.True(t, handled)
	landTrackPages(t, state, cmd)
	assert.Equal(t, serverName, state.source)
	assert.Equal(t, []int{0}, other.Offsets())
}

// TestTrackCanceledBySwitch covers a page in flight when the source changes: its request ends
// with the generation, and the canceled page is dropped without a log line or a failure row.
func TestTrackCanceledBySwitch(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	browser := listingTracks(t, source.LocalKey, 250, 250)
	other := listingTracks(t, designtest.ServerKey, 10, 10)
	state, lineup, _ := newTestTracks(t, boardRows, &logs,
		trackSource(source.LocalKey, localName, browser), trackSource(designtest.ServerKey, serverName, other))

	inFlight := openActive(state)
	require.NotNil(t, inFlight)
	require.True(t, lineup.next())

	msg, ok := inFlight().(pageMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.Err, context.Canceled)
	assert.Nil(t, state.land(&msg))

	require.NotNil(t, openActive(state))
	assert.Equal(t, "◐ loading tracks from Navidrome…", firstTrackRow(t, state))
	assert.Zero(t, logs.Len())
}

// TestTrackLand covers how a page lands:
//   - pages of an older generation or another source are dropped without a report.
//   - a source answering [errors.ErrUnsupported] shows the note. It reports it without a log
//     line, as a source that stays connected.
//   - any other failure is logged, shows the failure row and is reported, which takes the
//     source offline.
func TestTrackLand(t *testing.T) {
	t.Parallel()

	page := media.Page[media.Track]{Items: designtest.TrackListing(source.LocalKey, 3), Total: 3}
	unsupported := fmt.Errorf("load tracks: %w", errors.ErrUnsupported)

	// tests lists the page that lands, the first row it leaves, the outcome the lineup hears
	// of, whether it hears of one, and whether it is logged.
	tests := []struct {
		report   error
		name     string
		msg      pageMsg
		want     string
		reported bool
		logged   bool
	}{
		{
			name: "lands", msg: pageMsg{PageMsg: list.PageMsg[media.Track]{Err: nil, Key: source.LocalKey, Page: page, Index: 0, Gen: 1}},
			want: "Track 0", reported: true,
		},
		{
			name: "older generation", msg: pageMsg{PageMsg: list.PageMsg[media.Track]{Err: errTrackLoad, Key: source.LocalKey, Page: page, Index: 0, Gen: 0}},
			want: "◐ loading tracks from Local…",
		},
		{
			name: "other source", msg: pageMsg{PageMsg: list.PageMsg[media.Track]{Err: errTrackLoad, Key: designtest.ServerKey, Page: page, Index: 0, Gen: 1}},
			want: "◐ loading tracks from Local…",
		},
		{
			name: "unsupported", msg: pageMsg{PageMsg: list.PageMsg[media.Track]{Err: unsupported, Key: source.LocalKey, Page: page, Index: 0, Gen: 1}},
			want: "no track listing on Local", reported: true, report: unsupported,
		},
		{
			name: "failed", msg: pageMsg{PageMsg: list.PageMsg[media.Track]{Err: errTrackLoad, Key: source.LocalKey, Page: page, Index: 0, Gen: 1}},
			want: "× load failed · ctrl+r", reported: true, report: errTrackLoad, logged: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var logs bytes.Buffer

			src := trackSource(source.LocalKey, localName, listingTracks(t, source.LocalKey, 3, 3))
			state, lineup, _ := newTestTracks(t, boardRows, &logs, src)

			require.NotNil(t, openActive(state))
			assert.Nil(t, state.land(&tt.msg))

			report, reported := lineup.reports[source.LocalKey]
			assert.Equal(t, tt.reported, reported)
			assert.Equal(t, tt.report, report)
			assert.Equal(t, tt.want, firstTrackRow(t, state))
			assert.Equal(t, tt.logged, logs.Len() > 0)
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
	assert.Equal(t, 76, state.list.Position().Offset)

	landTrackPages(t, state, state.Resize(10))
	assert.Equal(t, 91, state.list.Position().Offset)

	landTrackPages(t, state, state.Resize(100))
	assert.Equal(t, []int{0, 100, 200}, browser.Offsets())
}

// TestListFavorites covers Favorites only:
//   - the view lists the favorites the caller gives, from the top, in place of the source's
//     tracks.
//   - it takes no count from them.
//   - it lists every track again after.
//   - a view with no favorites to list ignores it.
func TestListFavorites(t *testing.T) {
	t.Parallel()

	state, browser, _ := shownTracks(t, 250, 250)
	liked := listingTracks(t, source.LocalKey, 2, 2)
	state.deps.Favorites = func(key string) source.TrackBrowser {
		assert.Equal(t, source.LocalKey, key)

		return liked
	}
	lineup := lineupOf(state)

	landTrackPages(t, state, state.ListFavorites(lineup.active()))
	assert.True(t, state.FavoritesOnly())
	assert.Equal(t, []int{0}, liked.Offsets())
	assert.Equal(t, "2", state.list.Count())
	assert.Equal(t, map[string]int{source.LocalKey: 250}, lineup.tallies, "the favorites alone are no count")
	assert.Nil(t, state.ListFavorites(lineup.active()), "the view lists them already")

	landTrackPages(t, state, state.ListEvery(lineup.active()))
	assert.False(t, state.FavoritesOnly())
	assert.Equal(t, []int{0, 0}, browser.Offsets())
	assert.Nil(t, state.ListEvery(lineup.active()), "the view lists every track already")

	plain, _, _ := shownTracks(t, 3, 3)
	assert.Nil(t, plain.ListFavorites(lineupOf(plain).active()), "gofi keeps no favorites")
	assert.False(t, plain.FavoritesOnly())
}

// TestListing covers what the view tells its caller of its listing: the listed source, the
// cursor, the track under it, and the tracks that have loaded.
func TestListing(t *testing.T) {
	t.Parallel()

	state, browser, _ := shownTracks(t, 3, 3)

	landTrackPages(t, state, pressOf(t, state, "j"))

	assert.Equal(t, localName, state.Source())
	assert.Equal(t, 1, state.Cursor())

	track, ok := state.Focused()
	require.True(t, ok)
	assert.Equal(t, browser.Listing[1], track)
	assert.Equal(t, browser.Listing, slices.Collect(state.Tracks()))

	fresh, _, _ := newTestTracks(t, boardRows, &bytes.Buffer{})
	assert.Empty(t, fresh.Source(), "the view lists no source before it opens")

	_, ok = fresh.Focused()
	assert.False(t, ok)
}

// pressOf hands a key the view takes to a test view, with its lineup's active source.
func pressOf(t *testing.T, state *State, key string) tea.Cmd {
	t.Helper()

	cmd, ok := press(state, key)
	require.True(t, ok, "the view takes %s", key)

	return cmd
}
