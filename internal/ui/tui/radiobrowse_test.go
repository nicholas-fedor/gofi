// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/radio/browser"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// browseRig is a Browse with a directory, a player, a noter and an editor that record what they
// are asked.
type browseRig struct {
	// bs is Browse.
	bs *browseState
	// dir is the directory.
	dir *fakeDirectory
	// player records the plays.
	player *fakeRadioPlayer
	// noter records the stations played.
	noter *fakeNoter
	// editor records the stations added.
	editor *fakeEditor
}

// errDirectory stands in for a directory that does not answer.
var errDirectory = errors.New("no radio-browser server answered")

// newBrowseRig returns Browse over a directory that finds the Browse board's 250 stations, with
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
		bs: nil, dir: &fakeDirectory{found: browseBoardStations()}, player: &fakeRadioPlayer{},
		noter: &fakeNoter{}, editor: newFakeEditor(),
	}

	finder := radioFinder{root: t.Context(), dir: r.dir, noter: r.noter, adder: r.editor}
	r.bs = newBrowseState(&finder, r.player, testRun(t))
	r.bs.resize(radioBoardHeight - style.BorderCells - browseHead)

	return r
}

// settle runs cmd and every command the messages it delivers start in Browse, until none is
// left. Timers are not run, so a pause in typing never ends on its own.
//
// Parameters:
//   - t: the test.
//   - bs: Browse.
//   - cmd: the command, or nil.
func settle(t *testing.T, bs *browseState, cmd tea.Cmd) {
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
			follow, ok := bs.update(msg)
			require.True(t, ok, "a message of Browse: %T", msg)

			queue = append(queue, follow)
		}
	}
}

// TestStationBrowseStart covers the first query: the most voted stations first, a page of 100 from the
// start, and the first page enough for the rows that show, with the end of the listing unknown.
// A second start asks nothing.
func TestStationBrowseStart(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)

	settle(t, r.bs, r.bs.start())

	asked := r.dir.asked()
	require.Len(t, asked, 1)
	assert.Equal(t, browser.Query{Order: browser.OrderVotes, Reverse: true, Limit: paging.DefaultPageSize}, asked[0])

	length, more := r.bs.results.Length()
	assert.Equal(t, paging.DefaultPageSize, length)
	assert.True(t, more)

	assert.Nil(t, r.bs.start(), "Browse keeps its query when it opens again")
}

// TestStationBrowsePaging covers the cursor reaching the end of the first page asking for the second,
// and the third, shorter page ending the listing.
func TestStationBrowsePaging(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)
	settle(t, r.bs, r.bs.start())

	settle(t, r.bs, r.bs.point(80))
	assert.Equal(t, 80, r.bs.pos.Cursor)

	asked := r.dir.asked()
	require.Len(t, asked, 2)
	assert.Equal(t, paging.DefaultPageSize, asked[1].Offset)

	settle(t, r.bs, r.bs.move("G"))
	assert.Equal(t, 2*paging.DefaultPageSize-1, r.bs.pos.Cursor, "G goes to the last station loaded")

	length, more := r.bs.results.Length()
	assert.Equal(t, browseBoardTotal, length)
	assert.False(t, more)

	settle(t, r.bs, r.bs.move("G"))

	found, ok := r.bs.station()
	require.True(t, ok)
	assert.Equal(t, browseBoardStations()[browseBoardTotal-1].Name, found.Name)
}

// TestStationBrowseStaleAnswers covers the answers of a query a later one replaced being dropped, and
// the generation's context ending as the next query starts.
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
	r.dir.err = errDirectory

	settle(t, r.bs, r.bs.start())
	require.ErrorIs(t, r.bs.results.Err(), errDirectory)
	assert.Nil(t, r.bs.move("down"), "a failed listing asks nothing more")

	r.dir.err = nil

	cmd, ok := r.bs.key(keymap.Refresh)
	require.True(t, ok)
	settle(t, r.bs, cmd)

	require.NoError(t, r.bs.results.Err())

	length, _ := r.bs.results.Length()
	assert.Equal(t, paging.DefaultPageSize, length)
}

// TestStationBrowseResize covers a taller list asking for no page the prefetch covers, and a list with
// no room at all.
func TestStationBrowseResize(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)
	settle(t, r.bs, r.bs.start())

	assert.Nil(t, r.bs.resize(30))
	assert.Equal(t, 30, r.bs.rows)

	r.bs.resize(-4)
	assert.Zero(t, r.bs.rows)
}

// TestStationBrowseUpdate covers the messages Browse leaves for others, and a pause that follows an
// edit of no change.
func TestStationBrowseUpdate(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)

	_, ok := r.bs.update(stateMsg{})
	assert.False(t, ok)

	cmd, ok := r.bs.update(browseTickMsg{typed: r.bs.typed})
	assert.True(t, ok)
	assert.Nil(t, cmd, "a pause with the search unchanged asks nothing")

	r.bs.halt()
	r.bs.halt()
	assert.Nil(t, r.bs.cancel)
}
