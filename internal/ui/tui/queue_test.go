// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// fakeQueueControls records the controller calls of the Queue view and fails them with err.
type fakeQueueControls struct {
	// err fails every call when set.
	err error
	// jumps records the IDs passed to Jump, in order.
	jumps []uint64
	// removes records the IDs passed to Remove, in order.
	removes []uint64
	// moves records the IDs and offsets passed to Move, in order.
	moves []queueMove
	// clears counts the calls to Clear.
	clears int
	// reshuffles counts the calls to Reshuffle.
	reshuffles int
}

// queueMove is one call to Move.
type queueMove struct {
	// id is the entry ID.
	id uint64
	// offset is how far the entry moves.
	offset int
}

// fakeQueueControls stands in for the controller.
var _ queueControls = (*fakeQueueControls)(nil)

// Clear counts the call.
//
// Parameters:
//   - ctx: unused.
//
// Returns:
//   - error: err.
func (f *fakeQueueControls) Clear(context.Context) error {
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
func (f *fakeQueueControls) Jump(_ context.Context, id uint64) error {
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
func (f *fakeQueueControls) Move(_ context.Context, id uint64, offset int) error {
	f.moves = append(f.moves, queueMove{id: id, offset: offset})

	return f.err
}

// Remove records id.
//
// Parameters:
//   - ctx: unused.
//   - id: the entry ID, which is recorded.
//
// Returns:
//   - error: err.
func (f *fakeQueueControls) Remove(_ context.Context, id uint64) error {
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
func (f *fakeQueueControls) Reshuffle(context.Context) error {
	f.reshuffles++

	return f.err
}

// newTestQueue returns a Queue view state driven by a fake controller, whose calls run under
// the test's context and report failures as the model's call does. The panel is sized to show
// six entries.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *queueState: the state.
//   - *fakeQueueControls: the controller, for checking its calls.
func newTestQueue(t *testing.T) (*queueState, *fakeQueueControls) {
	t.Helper()

	ctrl := &fakeQueueControls{err: nil, jumps: nil, removes: nil, moves: nil, clears: 0, reshuffles: 0}
	ctx := t.Context()

	state := newQueueState(ctrl, func(fn func(ctx context.Context) error) tea.Cmd {
		return func() tea.Msg {
			err := fn(ctx)
			if err != nil {
				return errMsg{err: err}
			}

			return nil
		}
	})
	state.resize(6 + style.BorderCells + table.HeaderRows)

	return state, ctrl
}

// queueRunKey sends a key to the view and runs the command it returns.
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
func queueRunKey(t *testing.T, state *queueState, st *playback.State, key tea.KeyPressMsg) (tea.Msg, bool) {
	t.Helper()

	cmd, handled := state.key(key.String(), st)
	if cmd == nil {
		return nil, handled
	}

	return cmd(), handled
}

// TestQueueOpen covers the cursor taking the playing entry when the view opens, centered in a
// list longer than the panel, and the first entry while nothing plays.
func TestQueueOpen(t *testing.T) {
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

			state, _ := newTestQueue(t)
			st := queueBoardState()

			st.Current = 0
			if tc.playing >= 0 {
				st.Current = st.Queue[tc.playing].ID
			}

			state.open(&st)

			assert.Equal(t, tc.cursor, state.position(&st))
			assert.Equal(t, tc.offset, state.offset)
		})
	}
}

// TestQueueKeysDriveTheController covers enter jumping to the entry under the cursor, x
// removing it, J and K and the shifted arrows moving it, c clearing the queue and S shuffling
// the entries up next, with the shifted letters as a terminal that reports the shift key names
// them.
func TestQueueKeysDriveTheController(t *testing.T) {
	t.Parallel()

	state, ctrl := newTestQueue(t)
	st := queueBoardState()

	state.open(&st)
	state.move(&st, "down")
	state.move(&st, "down")

	keys := []string{keymap.Enter, "x", "J", "K", "shift+down", "shift+up", "shift+j", "shift+k", "c", "S", "shift+s"}

	for _, key := range keys {
		cmd, handled := state.key(key, &st)

		require.True(t, handled, key)
		require.NotNil(t, cmd, key)
		assert.Nil(t, cmd(), key)
	}

	blackMilk := st.Queue[queueBoardCursor].ID
	moves := make([]queueMove, 0, 6)

	for range 3 {
		moves = append(moves, queueMove{id: blackMilk, offset: 1}, queueMove{id: blackMilk, offset: -1})
	}

	assert.Equal(t, []uint64{blackMilk}, ctrl.jumps)
	assert.Equal(t, []uint64{blackMilk}, ctrl.removes)
	assert.Equal(t, moves, ctrl.moves)
	assert.Equal(t, 1, ctrl.clears)
	assert.Equal(t, 2, ctrl.reshuffles)
}

// TestQueueKeysReportFailures covers a failed controller call coming back as an errMsg.
func TestQueueKeysReportFailures(t *testing.T) {
	t.Parallel()

	state, ctrl := newTestQueue(t)
	ctrl.err = errRefused
	st := queueBoardState()

	msg, handled := queueRunKey(t, state, &st, tea.KeyPressMsg{Code: tea.KeyEnter})

	assert.True(t, handled)
	assert.Equal(t, errMsg{err: errRefused}, msg)
}

// TestQueueKeysLeaveOthers covers the keys the Queue view does not own passing through to the
// caller untouched, including the global playback keys.
func TestQueueKeysLeaveOthers(t *testing.T) {
	t.Parallel()

	state, ctrl := newTestQueue(t)
	st := queueBoardState()

	state.open(&st)

	for _, key := range []string{"s", "n", "p", "r", "q", "a", "/", "shift+left", "ctrl+r"} {
		cmd, handled := state.key(key, &st)

		assert.False(t, handled, key)
		assert.Nil(t, cmd, key)
	}

	assert.Equal(t, queueBoardPlaying, state.position(&st))
	assert.Empty(t, ctrl.jumps)
	assert.Empty(t, ctrl.removes)
	assert.Empty(t, ctrl.moves)
	assert.Zero(t, ctrl.clears)
	assert.Zero(t, ctrl.reshuffles)
}

// TestQueueListKeys covers the list keys moving the cursor through the queue and scrolling to
// keep it in view.
func TestQueueListKeys(t *testing.T) {
	t.Parallel()

	state, _ := newTestQueue(t)
	st := queueBoardState()

	state.open(&st)

	// steps lists each key with the cursor and scroll position after it.
	steps := []struct {
		key    tea.KeyPressMsg
		cursor int
		offset int
	}{
		{tea.KeyPressMsg{Code: tea.KeyDown}, 6, 2},
		{keyRune('j'), 7, 2},
		{keyRune('G'), 17, 12},
		{tea.KeyPressMsg{Code: tea.KeyPgUp}, 11, 11},
		{keyRune('k'), 10, 10},
		{tea.KeyPressMsg{Code: tea.KeyUp}, 9, 9},
		{keyRune('g'), 0, 0},
		{tea.KeyPressMsg{Code: tea.KeyPgDown}, 6, 1},
	}

	for _, step := range steps {
		msg, handled := queueRunKey(t, state, &st, step.key)

		require.True(t, handled, step.key.String())
		assert.Nil(t, msg, step.key.String())
		assert.Equal(t, step.cursor, state.position(&st), step.key.String())
		assert.Equal(t, step.offset, state.offset, step.key.String())
	}
}

// TestQueueCursorFollowsEntry covers the cursor staying on its entry when the play order
// changes, taking the entry that moves into its place when its entry is removed, and staying
// within a queue that shrinks below it.
func TestQueueCursorFollowsEntry(t *testing.T) {
	t.Parallel()

	state, ctrl := newTestQueue(t)
	st := queueBoardState()

	state.place(&st, queueBoardCursor)
	blackMilk := st.Queue[queueBoardCursor].ID

	// A shuffle moves Black Milk to the top, and the cursor goes with it.
	shuffled := st
	shuffled.Queue = append([]playback.Entry{st.Queue[queueBoardCursor]}, st.Queue[:queueBoardCursor]...)
	shuffled.Queue = append(shuffled.Queue, st.Queue[queueBoardCursor+1:]...)

	assert.Equal(t, 0, state.position(&shuffled))

	_, _ = queueRunKey(t, state, &shuffled, tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Equal(t, []uint64{blackMilk}, ctrl.jumps)

	// Removing Black Milk leaves the cursor at the top, on the entry that took its place.
	removed := shuffled
	removed.Queue = shuffled.Queue[1:]

	assert.Equal(t, 0, state.position(&removed))

	_, _ = queueRunKey(t, state, &removed, keyRune('x'))
	assert.Equal(t, []uint64{st.Queue[0].ID}, ctrl.removes)

	// A queue cut to nothing leaves no entry to act on.
	empty := playback.State{}

	assert.Equal(t, 0, state.position(&empty))

	for _, key := range []tea.KeyPressMsg{{Code: tea.KeyEnter}, keyRune('x'), keyRune('J'), {Code: tea.KeyDown}} {
		cmd, handled := state.key(key.String(), &empty)

		assert.True(t, handled, key.String())
		assert.Nil(t, cmd, key.String())
	}

	assert.Len(t, ctrl.jumps, 1)
	assert.Len(t, ctrl.removes, 1)
	assert.Empty(t, ctrl.moves)
}

// TestQueueCursorClampsToShorterQueue covers the cursor moving up to the last entry when the
// entries from its own on are removed.
func TestQueueCursorClampsToShorterQueue(t *testing.T) {
	t.Parallel()

	state, _ := newTestQueue(t)
	st := queueBoardState()

	state.place(&st, len(st.Queue)-1)

	st.Queue = st.Queue[:4]

	assert.Equal(t, 3, state.position(&st))
}

// TestQueueResize covers the visible rows following the panel height, and a panel too low for
// any row.
func TestQueueResize(t *testing.T) {
	t.Parallel()

	state := newQueueState(nil, nil)

	state.resize(29)
	assert.Equal(t, 25, state.rows)

	state.resize(3)
	assert.Equal(t, 0, state.rows)
}
