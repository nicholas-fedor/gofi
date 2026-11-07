// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue

import (
	"context"
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
)

// failMsg is the message the test's call turns a failed controller call into.
type failMsg struct {
	// err is the failure.
	err error
}

// fakeControls records the controller calls of the Queue view and fails them with err.
type fakeControls struct {
	// err fails every call when set.
	err error
	// jumps records the IDs passed to Jump, in order.
	jumps []uint64
	// removes records the IDs passed to Remove, in order.
	removes []uint64
	// moves records the IDs and offsets passed to Move, in order.
	moves []moveCall
	// clears counts the calls to Clear.
	clears int
	// reshuffles counts the calls to Reshuffle.
	reshuffles int
}

// moveCall is one call to Move.
type moveCall struct {
	// id is the entry ID.
	id uint64
	// offset is how far the entry moves.
	offset int
}

// fakeControls stands in for the controller.
var _ panel.Player = (*fakeControls)(nil)

// errRefused is the failure the fake controller reports when a test sets it.
var errRefused = errors.New("refused")

// Clear counts the call.
//
// Parameters:
//   - ctx: unused.
//
// Returns:
// Add appends nothing, since the Queue view adds no tracks.
//
// Returns:
//   - error: the set failure.
func (f *fakeControls) Add(context.Context, []queue.Item) error {
	return f.err
}

// - error: err.
func (f *fakeControls) Clear(context.Context) error {
	f.clears++

	return f.err
}

// Jump records id.
//
// Parameters:
//   - ctx: unused.
//   - id: the entry ID, which is recorded.
//
// Returns:
//   - error: err.
func (f *fakeControls) Jump(_ context.Context, id uint64) error {
	f.jumps = append(f.jumps, id)

	return f.err
}

// Move records id and offset.
//
// Parameters:
//   - ctx: unused.
//   - id: the entry ID, which is recorded.
//   - offset: how far the entry moves, which is recorded.
//
// Returns:
//   - error: err.
func (f *fakeControls) Move(_ context.Context, id uint64, offset int) error {
	f.moves = append(f.moves, moveCall{id: id, offset: offset})

	return f.err
}

// Remove records id.
//
// Parameters:
//   - ctx: unused.
//   - id: the entry ID, which is recorded.
//
// Returns:
// Play plays nothing, since the Queue view starts no new queue.
//
// Returns:
//   - error: the set failure.
func (f *fakeControls) Play(context.Context, []queue.Item, int) error {
	return f.err
}

// - error: err.
func (f *fakeControls) Remove(_ context.Context, id uint64) error {
	f.removes = append(f.removes, id)

	return f.err
}

// Reshuffle counts the call.
//
// Parameters:
//   - ctx: unused.
//
// Returns:
//   - error: err.
func (f *fakeControls) Reshuffle(context.Context) error {
	f.reshuffles++

	return f.err
}

// SetShuffle changes nothing, since the Queue view's keys leave shuffle alone.
//
// Returns:
//   - error: the set failure.
func (f *fakeControls) SetShuffle(context.Context, bool) error {
	return f.err
}

// newTestState returns a Queue view state driven by a fake controller, whose calls run under
// the test's context and report failures as the model's call does. The panel is sized to show
// six entries.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *State: the state.
//   - *fakeControls: the controller, for checking its calls.
func newTestState(t *testing.T) (*State, *fakeControls) {
	t.Helper()

	ctrl := &fakeControls{err: nil, jumps: nil, removes: nil, moves: nil, clears: 0, reshuffles: 0}
	ctx := t.Context()

	state := New(&panel.Runtime{Player: ctrl, Call: func(fn func(ctx context.Context) error) tea.Cmd {
		return func() tea.Msg {
			err := fn(ctx)
			if err != nil {
				return failMsg{err: err}
			}

			return nil
		}
	}, State: nil, Gone: nil})
	state.Resize(layout.Rect{Col: 0, Row: 0, Width: 0, Height: 6 + style.BorderCells + table.HeaderRows})

	return state, ctrl
}

// openAt opens the view while st is the snapshot it reads, as the root's latest is.
//
// Parameters:
//   - state: the view state.
//   - st: the playback state whose queue shows.
func openAt(state *State, st *playback.State) {
	state.rt.State = func() *playback.State { return st }

	state.Open()
}

// keyAt hands a key to the view while st is the snapshot it reads, as the root's latest is.
//
// Parameters:
//   - state: the view state.
//   - key: the key press.
//   - st: the playback state whose queue shows.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the view handled the key.
func keyAt(state *State, key string, st *playback.State) (tea.Cmd, bool) {
	state.rt.State = func() *playback.State { return st }

	return state.Key(key, "")
}

// clickAt hands a click to the view while st is the snapshot it reads.
//
// Parameters:
//   - state: the view state.
//   - tag: the tag of the zone the click hit.
//   - st: the playback state whose queue shows.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether the zone is the view's.
func clickAt(state *State, tag any, st *playback.State) (tea.Cmd, bool) {
	state.rt.State = func() *playback.State { return st }

	return state.Click(tag)
}

// doubleClickAt hands a double-click to the view while st is the snapshot it reads.
//
// Parameters:
//   - state: the view state.
//   - tag: the tag of the zone the double-click hit.
//   - st: the playback state whose queue shows.
//
// Returns:
//   - tea.Cmd: the command the double-click starts, or nil.
//   - bool: whether the zone is one the view opens.
func doubleClickAt(state *State, tag any, st *playback.State) (tea.Cmd, bool) {
	state.rt.State = func() *playback.State { return st }

	return state.DoubleClick(tag)
}

// scrollAt hands a step of the wheel to the view while st is the snapshot it reads.
//
// Parameters:
//   - state: the view state.
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up or keymap.Down.
//   - st: the playback state whose queue shows.
//
// Returns:
//   - tea.Cmd: the command the step starts, or nil.
//   - bool: whether the zone is one the view scrolls.
func scrollAt(state *State, tag any, key string, st *playback.State) (tea.Cmd, bool) {
	state.rt.State = func() *playback.State { return st }

	return state.Scroll(tag, key)
}

// keyRune returns the key press of a printable character.
//
// Parameters:
//   - r: the character.
//
// Returns:
//   - tea.KeyPressMsg: the key press.
func keyRune(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Text: string(r)}
}

// runKey sends a key to the view and runs the command it returns.
//
// Parameters:
//   - t: the test.
//   - state: the view state.
//   - st: the playback state whose queue shows.
//   - key: the key press.
//
// Returns:
//   - tea.Msg: the command's message, or nil when the key starts no command.
//   - bool: whether the view handled the key.
func runKey(t *testing.T, state *State, st *playback.State, key tea.KeyPressMsg) (tea.Msg, bool) {
	t.Helper()

	cmd, handled := keyAt(state, key.String(), st)
	if cmd == nil {
		return nil, handled
	}

	return cmd(), handled
}

// TestOpen covers the cursor taking the playing entry when the view opens, centered in a
// list longer than the panel. While nothing plays, the cursor takes the first entry.
func TestOpen(t *testing.T) {
	t.Parallel()

	// cases pairs the playing position with where the cursor and scroll position land.
	cases := []struct {
		name    string
		playing int
		cursor  int
		offset  int
	}{
		{name: "near the top", playing: 1, cursor: 1, offset: 0},
		{name: "middle", playing: 9, cursor: 9, offset: 6},
		{name: "near the end", playing: 16, cursor: 16, offset: 12},
		{name: "nothing plays", playing: -1, cursor: 0, offset: 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			state, _ := newTestState(t)
			st := designtest.QueueState()

			st.Current = 0
			if tc.playing >= 0 {
				st.Current = st.Queue[tc.playing].ID
			}

			openAt(state, &st)

			assert.Equal(t, tc.cursor, state.Position(&st))
			assert.Equal(t, tc.offset, state.offset)
		})
	}
}

// TestCursorFollowsEntry covers the cursor as the queue changes:
//   - it stays on its entry when the play order changes.
//   - it takes the entry that moves into its place when its entry is removed.
//   - it stays within a queue that shrinks below it.
func TestCursorFollowsEntry(t *testing.T) {
	t.Parallel()

	state, ctrl := newTestState(t)
	st := designtest.QueueState()

	state.place(&st, designtest.QueueCursor)
	blackMilk := st.Queue[designtest.QueueCursor].ID

	// A shuffle moves Black Milk to the top, and the cursor goes with it.
	shuffled := st
	shuffled.Queue = append([]queue.Entry{st.Queue[designtest.QueueCursor]}, st.Queue[:designtest.QueueCursor]...)
	shuffled.Queue = append(shuffled.Queue, st.Queue[designtest.QueueCursor+1:]...)

	assert.Equal(t, 0, state.Position(&shuffled))

	_, _ = runKey(t, state, &shuffled, tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Equal(t, []uint64{blackMilk}, ctrl.jumps)

	// Removing Black Milk leaves the cursor at the top, on the entry that took its place.
	removed := shuffled
	removed.Queue = shuffled.Queue[1:]

	assert.Equal(t, 0, state.Position(&removed))

	_, _ = runKey(t, state, &removed, keyRune('x'))
	assert.Equal(t, []uint64{st.Queue[0].ID}, ctrl.removes)

	// A queue cut to nothing leaves no entry to act on.
	empty := playback.State{}

	assert.Equal(t, 0, state.Position(&empty))

	for _, key := range []tea.KeyPressMsg{{Code: tea.KeyEnter}, keyRune('x'), keyRune('J'), {Code: tea.KeyDown}} {
		cmd, handled := keyAt(state, key.String(), &empty)

		assert.True(t, handled, key.String())
		assert.Nil(t, cmd, key.String())
	}

	assert.Len(t, ctrl.jumps, 1)
	assert.Len(t, ctrl.removes, 1)
	assert.Empty(t, ctrl.moves)
}

// TestCursorClampsToShorterQueue covers the cursor moving up to the last entry when the
// entries from its own on are removed.
func TestCursorClampsToShorterQueue(t *testing.T) {
	t.Parallel()

	state, _ := newTestState(t)
	st := designtest.QueueState()

	state.place(&st, len(st.Queue)-1)

	st.Queue = st.Queue[:4]

	assert.Equal(t, 3, state.Position(&st))
}

// TestResize covers the visible rows following the panel height, and a panel too low for
// any row.
func TestResize(t *testing.T) {
	t.Parallel()

	state := New(&panel.Runtime{Player: nil, Call: nil, State: nil, Gone: nil})

	state.Resize(layout.Rect{Col: 0, Row: 0, Width: 0, Height: 29})
	assert.Equal(t, 25, state.rows)

	state.Resize(layout.Rect{Col: 0, Row: 0, Width: 0, Height: 3})
	assert.Equal(t, 0, state.rows)
}

// TestFocused covers the row under the cursor, which the shared keys act on: none for an empty
// queue, and the entry under the cursor otherwise.
func TestFocused(t *testing.T) {
	t.Parallel()

	state, _ := newTestState(t)
	empty := playback.State{}

	openAt(state, &empty)

	_, ok := state.Focused()
	assert.False(t, ok, "an empty queue has no row")

	st := designtest.QueueState()
	openAt(state, &st)

	row, ok := state.Focused()
	require.True(t, ok)
	require.NotNil(t, row.Item)
	assert.Equal(t, st.Queue[state.Position(&st)].Item.Title, row.Item.Title)
	assert.Equal(t, favorites.KindTrack, row.Kind)

	_, took := state.Update(nil)
	assert.False(t, took, "the view sends no message of its own")
}

// TestMarked covers the keys the view asks the favorites about: a track's as a track, and a radio
// stream's under its address.
func TestMarked(t *testing.T) {
	t.Parallel()

	state, _ := newTestState(t)
	angel := queue.Item{Source: source.LocalKey, Ref: "angel.flac", Title: "Angel"}
	st := playback.State{Queue: []queue.Entry{
		{Item: angel, ID: 1}, {Item: stations.Item("Groove Salad", "https://groove.example/stream", "", 0), ID: 2},
	}}

	openAt(state, &st)

	assert.Equal(t, []favorites.Key{
		favorites.TrackKey(source.LocalKey, "angel.flac"), favorites.StreamKey("https://groove.example/stream"),
	}, state.Marked(nil))
	assert.Nil(t, state.Art(layout.Rect{}))
	assert.Equal(t, []string{Title}, state.Crumbs())
}
