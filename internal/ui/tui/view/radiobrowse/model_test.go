// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radiobrowse

import (
	"context"
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// failMsg is the message the test's call turns a failed controller call into.
type failMsg struct {
	// err is the failure.
	err error
}

// fakePlayer records the plays it receives.
type fakePlayer struct {
	// err fails every call when set.
	err error
	// played records the items of each Play call.
	played [][]playback.Item
}

// browseRig is a Browse with a directory, a player, a noter and an editor that record what they
// are asked.
type browseRig struct {
	// bs is Browse.
	bs *State
	// dir is the directory.
	dir *designtest.Directory
	// player records the plays.
	player *fakePlayer
	// noter records the stations played.
	noter *designtest.Noter
	// editor records the stations added.
	editor *designtest.Stations
}

// The fake stands in for the controller.
var _ Controls = (*fakePlayer)(nil)

// Errors the fakes report.
var (
	// errDirectory stands in for a directory that does not answer.
	errDirectory = errors.New("no radio-browser server answered")
	// errPlayer stands in for a controller that refuses a play.
	errPlayer = errors.New("the player refused")
)

// Play records the call.
//
// Parameters:
//   - items: the items, which are recorded.
//
// Returns:
//   - error: err.
func (f *fakePlayer) Play(_ context.Context, items []playback.Item, _ int) error {
	f.played = append(f.played, items)

	return f.err
}

// newBrowseRig returns Browse over a directory that finds the Browse board's 250 stations. It has
// 22 rows of stations, as the 120x36 board shows, and nothing asked yet.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *browseRig: the rig.
func newBrowseRig(t *testing.T) *browseRig {
	t.Helper()

	r := &browseRig{
		bs: nil, dir: designtest.NewDirectory(designtest.BrowseStations()), player: &fakePlayer{},
		noter: designtest.NewNoter(), editor: designtest.NewStations(),
	}

	r.bs = New(t.Context(), Deps{
		Directory: r.dir, Noter: r.noter, Adder: r.editor, Ctrl: r.player, Run: designtest.Run(t),
		Call: func(fn func(ctx context.Context) error) tea.Cmd {
			return func() tea.Msg {
				if err := fn(t.Context()); err != nil {
					return failMsg{err: err}
				}

				return nil
			}
		},
	})
	r.bs.Resize(designtest.RadioPanel().Height - style.BorderCells)

	return r
}

// settle runs cmd and every command the messages it delivers start in Browse, until none is
// left. Timers are not run, so a pause in typing never ends on its own.
//
// Parameters:
//   - t: the test.
//   - bs: Browse.
//   - cmd: the command, or nil.
func settle(t *testing.T, bs *State, cmd tea.Cmd) {
	t.Helper()

	queue := []tea.Cmd{cmd}

	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]

		if next == nil {
			continue
		}

		switch msg := next().(type) {
		case tea.BatchMsg:
			queue = append(queue, msg...)
		case nil:
			// The command delivered nothing.
		default:
			follow, ok := bs.Update(msg)
			require.True(t, ok, "a message of Browse: %T", msg)

			queue = append(queue, follow)
		}
	}
}

// TestBrowseOpen covers opening and closing Browse:
//   - it shows once it opens, with its first query asked.
//   - it closes again with its picker and its field.
//   - a nil Browse's picker closes as a no-op.
func TestBrowseOpen(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)
	assert.False(t, r.bs.Showing())
	assert.Empty(t, r.dir.Asked(), "nothing is asked before Browse opens")

	settle(t, r.bs, r.bs.Open())
	assert.True(t, r.bs.Showing())
	assert.Len(t, r.dir.Asked(), 1)

	_, _ = r.bs.Key(keymap.Search)
	assert.True(t, r.bs.Typing())

	settle(t, r.bs, r.bs.openPicker(PickTag))
	assert.True(t, r.bs.Picking())
	assert.False(t, r.bs.Typing(), "a picker takes the focus from the field")

	r.bs.ClosePicker()
	assert.False(t, r.bs.Picking())

	_, _ = r.bs.Key(keymap.Search)
	r.bs.Close()
	assert.False(t, r.bs.Showing())
	assert.False(t, r.bs.Typing())

	settle(t, r.bs, r.bs.Open())
	assert.Len(t, r.dir.Asked(), 1, "Browse keeps its stations when it opens again")

	var none *State

	none.ClosePicker()
	assert.False(t, none.Picking(), "a nil Browse has no picker to close")
}

// TestStationBrowseStart covers the first query:
//   - the most voted stations first.
//   - a page of 100 from the start.
//   - the first page enough for the rows that show, with the end of the listing unknown.
//
// A second start asks nothing.
func TestStationBrowseStart(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)

	settle(t, r.bs, r.bs.start())

	asked := r.dir.Asked()
	require.Len(t, asked, 1)
	assert.Equal(t, directory.Query{Order: directory.OrderVotes, Reverse: true, Limit: paging.DefaultPageSize}, asked[0])

	length, more := r.bs.results.Length()
	assert.Equal(t, paging.DefaultPageSize, length)
	assert.True(t, more)

	assert.Nil(t, r.bs.start(), "Browse keeps its query when it opens again")
}

// TestStationBrowsePaging covers the cursor reaching the end of the first page asking for the
// second. The third page is shorter and ends the listing.
func TestStationBrowsePaging(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)
	settle(t, r.bs, r.bs.start())

	settle(t, r.bs, r.bs.point(80))
	assert.Equal(t, 80, r.bs.results.Cursor())

	asked := r.dir.Asked()
	require.Len(t, asked, 2)
	assert.Equal(t, paging.DefaultPageSize, asked[1].Offset)

	settle(t, r.bs, r.bs.move("G"))
	assert.Equal(t, 2*paging.DefaultPageSize-1, r.bs.results.Cursor(), "G goes to the last station loaded")

	length, more := r.bs.results.Length()
	assert.Equal(t, designtest.BrowseTotal, length)
	assert.False(t, more)

	settle(t, r.bs, r.bs.move("G"))

	found, ok := r.bs.Station()
	require.True(t, ok)
	assert.Equal(t, designtest.BrowseStations()[designtest.BrowseTotal-1].Name, found.Name)
}

// TestStationBrowseStaleAnswers covers the answers of a query a later one replaced being dropped,
// and the generation's context ending as the next query starts.
func TestStationBrowseStaleAnswers(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)

	first := r.bs.start()
	ctx := r.bs.ctx

	second := r.bs.restart()
	require.Error(t, ctx.Err(), "the first query's requests end")

	settle(t, r.bs, first)

	length, _ := r.bs.results.Length()
	assert.Zero(t, length, "the first query's answer is dropped")

	settle(t, r.bs, second)

	length, _ = r.bs.results.Length()
	assert.Equal(t, paging.DefaultPageSize, length)
}

// TestStationBrowseFailure covers a page that fails: the failure stays until ctrl+r asks again, and
// nothing more is asked meanwhile.
func TestStationBrowseFailure(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)
	r.dir.Err = errDirectory

	settle(t, r.bs, r.bs.start())
	require.ErrorIs(t, r.bs.results.Err(), errDirectory)
	assert.Nil(t, r.bs.move("down"), "a failed listing asks nothing more")

	r.dir.Err = nil

	cmd, ok := r.bs.Key(keymap.Refresh)
	require.True(t, ok)
	settle(t, r.bs, cmd)

	require.NoError(t, r.bs.results.Err())

	length, _ := r.bs.results.Length()
	assert.Equal(t, paging.DefaultPageSize, length)
}

// TestStationBrowseResize covers a taller list asking for no page the prefetch covers, and a list
// with no room at all.
func TestStationBrowseResize(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)
	settle(t, r.bs, r.bs.start())

	assert.Nil(t, r.bs.fit(30))

	r.bs.fit(-4)
	assert.Equal(t, 0, r.bs.results.Visible(0).Offset, "a list with no room shows from its first station")
}

// TestStationBrowseHalt covers ending the requests in flight, once or twice over.
func TestStationBrowseHalt(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)
	settle(t, r.bs, r.bs.start())

	ctx := r.bs.ctx

	r.bs.halt()
	r.bs.halt()
	assert.Nil(t, r.bs.cancel)
	require.Error(t, ctx.Err(), "the query's requests end")
}
