// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package table

import (
	"context"
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// failMsg is the message the test's call turns a failed controller call into.
type failMsg struct {
	// err is the failure.
	err error
}

// errRefused is the failure a test's mock controller reports.
var errRefused = errors.New("refused")

// newTestCursor returns a queue cursor driven by a mock controller with no expectations set,
// whose calls run under the test's context and report failures as the model's call does. The
// list shows six entries.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *QueueCursor: the cursor.
//   - *mocks.MockQueuePlayer: the controller mock, for setting expectations.
func newTestCursor(t *testing.T) (*QueueCursor, *mocks.MockQueuePlayer) {
	t.Helper()

	ctrl := mocks.NewMockQueuePlayer(t)
	ctx := t.Context()

	cursor := NewQueueCursor(ctrl, func(fn func(ctx context.Context) error) tea.Cmd {
		return func() tea.Msg {
			err := fn(ctx)
			if err != nil {
				return failMsg{err: err}
			}

			return nil
		}
	}, nil)
	cursor.Fit(6)

	return cursor, ctrl
}

// openAt opens the list while st is the snapshot the cursor reads, as the root's latest is.
//
// Parameters:
//   - cursor: the cursor.
//   - st: the playback state whose queue shows.
func openAt(cursor *QueueCursor, st *playback.State) {
	cursor.state = func() *playback.State { return st }

	cursor.Open()
}

// keyAt hands a key to the cursor while st is the snapshot it reads, as the root's latest is.
//
// Parameters:
//   - cursor: the cursor.
//   - key: the key press.
//   - st: the playback state whose queue shows.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the cursor handled the key.
func keyAt(cursor *QueueCursor, key string, st *playback.State) (tea.Cmd, bool) {
	cursor.state = func() *playback.State { return st }

	return cursor.Key(key)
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

// runKey sends a key to the cursor and runs the command it returns.
//
// Parameters:
//   - t: the test.
//   - cursor: the cursor.
//   - st: the playback state whose queue shows.
//   - key: the key press.
//
// Returns:
//   - tea.Msg: the command's message, or nil when the key starts no command.
//   - bool: whether the cursor handled the key.
func runKey(t *testing.T, cursor *QueueCursor, st *playback.State, key tea.KeyPressMsg) (tea.Msg, bool) {
	t.Helper()

	cmd, handled := keyAt(cursor, key.String(), st)
	if cmd == nil {
		return nil, handled
	}

	return cmd(), handled
}

// TestKeysDriveTheController covers the keys that call the controller:
//   - enter jumps to the entry under the cursor.
//   - x removes it.
//   - J and K move it.
//   - c clears the queue.
//   - S shuffles the entries up next.
//
// The shifted letters come as a terminal that reports the shift key names them.
func TestKeysDriveTheController(t *testing.T) {
	t.Parallel()

	cursor, ctrl := newTestCursor(t)
	st := designtest.QueueState()
	blackMilk := st.Queue[designtest.QueueCursor].ID

	mock.InOrder(
		ctrl.EXPECT().Jump(mock.Anything, blackMilk).Return(nil).Once(),
		ctrl.EXPECT().Remove(mock.Anything, blackMilk).Return(nil).Once(),
		ctrl.EXPECT().Move(mock.Anything, blackMilk, 1).Return(nil).Once(),
		ctrl.EXPECT().Move(mock.Anything, blackMilk, -1).Return(nil).Once(),
		ctrl.EXPECT().Move(mock.Anything, blackMilk, 1).Return(nil).Once(),
		ctrl.EXPECT().Move(mock.Anything, blackMilk, -1).Return(nil).Once(),
		ctrl.EXPECT().Clear(mock.Anything).Return(nil).Once(),
		ctrl.EXPECT().Reshuffle(mock.Anything).Return(nil).Twice(),
	)

	openAt(cursor, &st)
	cursor.move(&st, "down")
	cursor.move(&st, "down")

	keys := []string{keymap.Enter, "x", "J", "K", "shift+j", "shift+k", "c", "S", "shift+s"}

	for _, key := range keys {
		cmd, handled := keyAt(cursor, key, &st)

		require.True(t, handled, key)
		require.NotNil(t, cmd, key)
		assert.Nil(t, cmd(), key)
	}
}

// TestKeysReportFailures covers a failed controller call coming back as a failure message.
func TestKeysReportFailures(t *testing.T) {
	t.Parallel()

	cursor, ctrl := newTestCursor(t)
	st := designtest.QueueState()

	ctrl.EXPECT().Jump(mock.Anything, st.Queue[0].ID).Return(errRefused).Once()

	msg, handled := runKey(t, cursor, &st, tea.KeyPressMsg{Code: tea.KeyEnter})

	assert.True(t, handled)
	assert.Equal(t, failMsg{err: errRefused}, msg)
}

// TestKeysLeaveOthers covers the keys the queue's list does not own passing through to the
// caller untouched, including the global playback keys. The mock controller fails the test on
// any call.
func TestKeysLeaveOthers(t *testing.T) {
	t.Parallel()

	cursor, _ := newTestCursor(t)
	st := designtest.QueueState()

	openAt(cursor, &st)

	for _, key := range []string{"s", "n", "p", "r", "q", "a", "/", "shift+left", "ctrl+r"} {
		cmd, handled := keyAt(cursor, key, &st)

		assert.False(t, handled, key)
		assert.Nil(t, cmd, key)
	}

	assert.Equal(t, designtest.QueuePlaying, cursor.Position(&st))
}

// TestListKeys covers the list keys moving the cursor through the queue and scrolling to
// keep it in view.
func TestListKeys(t *testing.T) {
	t.Parallel()

	cursor, _ := newTestCursor(t)
	st := designtest.QueueState()

	openAt(cursor, &st)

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
		msg, handled := runKey(t, cursor, &st, step.key)

		require.True(t, handled, step.key.String())
		assert.Nil(t, msg, step.key.String())
		assert.Equal(t, step.cursor, cursor.Position(&st), step.key.String())
		assert.Equal(t, step.offset, cursor.offset, step.key.String())
	}
}

// TestOpen covers the cursor taking the playing entry when the list opens, centered in a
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

			cursor, _ := newTestCursor(t)
			st := designtest.QueueState()

			st.Current = 0
			if tc.playing >= 0 {
				st.Current = st.Queue[tc.playing].ID
			}

			openAt(cursor, &st)

			assert.Equal(t, tc.cursor, cursor.Position(&st))
			assert.Equal(t, tc.offset, cursor.offset)
		})
	}
}

// TestCursorFollowsEntry covers the cursor as the queue changes:
//   - it stays on its entry when the play order changes.
//   - it takes the entry that moves into its place when its entry is removed.
//   - it stays within a queue that shrinks below it.
//
// The mock controller fails the test on any call beyond the one jump and the one removal.
func TestCursorFollowsEntry(t *testing.T) {
	t.Parallel()

	cursor, ctrl := newTestCursor(t)
	st := designtest.QueueState()

	cursor.place(&st, designtest.QueueCursor)
	blackMilk := st.Queue[designtest.QueueCursor].ID

	mock.InOrder(
		ctrl.EXPECT().Jump(mock.Anything, blackMilk).Return(nil).Once(),
		ctrl.EXPECT().Remove(mock.Anything, st.Queue[0].ID).Return(nil).Once(),
	)

	// A shuffle moves Black Milk to the top, and the cursor goes with it.
	shuffled := st
	shuffled.Queue = append([]queue.Entry{st.Queue[designtest.QueueCursor]}, st.Queue[:designtest.QueueCursor]...)
	shuffled.Queue = append(shuffled.Queue, st.Queue[designtest.QueueCursor+1:]...)

	assert.Equal(t, 0, cursor.Position(&shuffled))

	_, _ = runKey(t, cursor, &shuffled, tea.KeyPressMsg{Code: tea.KeyEnter})

	// Removing Black Milk leaves the cursor at the top, on the entry that took its place.
	removed := shuffled
	removed.Queue = shuffled.Queue[1:]

	assert.Equal(t, 0, cursor.Position(&removed))

	_, _ = runKey(t, cursor, &removed, keyRune('x'))

	// A queue cut to nothing leaves no entry to act on.
	empty := playback.State{}

	assert.Equal(t, 0, cursor.Position(&empty))

	for _, key := range []tea.KeyPressMsg{{Code: tea.KeyEnter}, keyRune('x'), keyRune('J'), {Code: tea.KeyDown}} {
		cmd, handled := keyAt(cursor, key.String(), &empty)

		assert.True(t, handled, key.String())
		assert.Nil(t, cmd, key.String())
	}
}

// TestCursorClampsToShorterQueue covers the cursor moving up to the last entry when the
// entries from its own on are removed.
func TestCursorClampsToShorterQueue(t *testing.T) {
	t.Parallel()

	cursor, _ := newTestCursor(t)
	st := designtest.QueueState()

	cursor.place(&st, len(st.Queue)-1)

	st.Queue = st.Queue[:4]

	assert.Equal(t, 3, cursor.Position(&st))
}

// TestPoint covers a click keeping the entries that show where they are, rather than scrolling
// the picked entry into the middle.
func TestPoint(t *testing.T) {
	t.Parallel()

	cursor, _ := newTestCursor(t)
	st := designtest.QueueState()

	openAt(cursor, &st)
	offset := cursor.offset

	cursor.Point(&st, offset+1)

	assert.Equal(t, offset, cursor.offset)
	assert.Equal(t, offset+1, cursor.Position(&st))
}

// TestScrollWindow covers the wheel and a scrollbar moving the list's window:
//   - the wheel scrolls 3 entries a step.
//   - a scrollbar moves the window to the entry it gives, kept within the queue.
//   - the cursor stays on its entry while the window moves away from it.
//   - a key that moves the cursor brings it back into view.
func TestScrollWindow(t *testing.T) {
	t.Parallel()

	cursor, _ := newTestCursor(t)
	st := designtest.QueueState()

	openAt(cursor, &st)
	top := cursor.Top(&st, 6)

	cursor.Wheel(keymap.Down)
	assert.Equal(t, top+3, cursor.Top(&st, 6))
	assert.Equal(t, designtest.QueuePlaying, cursor.Position(&st))

	cursor.ScrollTo(100, 6)
	assert.Equal(t, len(st.Queue)-6, cursor.Top(&st, 6), "the window ends at the last entry")
	assert.Equal(t, designtest.QueuePlaying, cursor.Position(&st))

	_, handled := keyAt(cursor, keymap.Down, &st)
	require.True(t, handled)

	shown := cursor.Top(&st, 6)
	assert.Equal(t, designtest.QueuePlaying+1, cursor.Position(&st))
	assert.LessOrEqual(t, shown, cursor.Position(&st))
	assert.Greater(t, shown+6, cursor.Position(&st))
}
