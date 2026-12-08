// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// unknownID is a queue entry ID that no entry of a test's queue has.
const unknownID = 999

// TestMove covers moving entries while the third of five plays, with shuffle off and on. Entries
// move up and down and stop at both ends. The playing entry itself moves too, and an unknown ID
// fails. Playback is never interrupted. Turning shuffle off afterwards returns to the added
// order.
func TestMove(t *testing.T) {
	t.Parallel()

	// tests lists the play order position of the entry to move (-1 for an unknown ID), the
	// offset, the error, and the play order after as positions in the order before.
	tests := []struct {
		err    error
		name   string
		want   []int
		pos    int
		offset int
	}{
		{name: "down", pos: 0, offset: 3, want: []int{1, 2, 3, 0, 4}},
		{name: "up", pos: 4, offset: -3, want: []int{0, 4, 1, 2, 3}},
		{name: "clamped at the end", pos: 1, offset: 99, want: []int{0, 2, 3, 4, 1}},
		{name: "clamped at the start", pos: 3, offset: -99, want: []int{3, 0, 1, 2, 4}},
		{name: "the playing entry", pos: 2, offset: 1, want: []int{0, 1, 3, 2, 4}},
		{name: "unknown", pos: -1, offset: 1, want: []int{0, 1, 2, 3, 4}, err: ErrNotFound},
	}

	for _, shuffle := range []bool{false, true} {
		for _, tt := range tests {
			name := tt.name
			if shuffle {
				name += " with shuffle"
			}

			t.Run(name, func(t *testing.T) {
				t.Parallel()

				ctx := t.Context()
				h := newHarness(t, uniform(1000, "a", "b", "c", "d", "e"))
				require.NoError(t, h.c.SetShuffle(ctx, shuffle))
				require.NoError(t, h.c.Play(ctx, items("a", "b", "c", "d", "e"), 0))

				st := h.settle(t)
				require.NoError(t, h.c.Jump(ctx, st.Queue[2].ID))

				before := h.play(t, 30)
				order := refs(&before)

				id := uint64(unknownID)
				if tt.pos >= 0 {
					id = before.Queue[tt.pos].ID
				}

				require.ErrorIs(t, h.c.Move(ctx, id, tt.offset), tt.err)

				want := make([]string, 0, len(tt.want))
				for _, pos := range tt.want {
					want = append(want, order[pos])
				}

				st = h.settle(t)
				assert.Equal(t, want, refs(&st))
				assert.Equal(t, order[2], current(&st), "the current entry stays current")
				assert.Equal(t, StatusPlaying, st.Status)
				assert.Equal(t, 30*time.Millisecond, st.Position, "playback is not interrupted")
				assert.Equal(t, shuffle, st.Shuffle)

				require.NoError(t, h.c.SetShuffle(ctx, false))

				st = h.settle(t)
				if shuffle {
					assert.Equal(t, []string{"a", "b", "c", "d", "e"}, refs(&st),
						"turning shuffle off returns to the added order")
				} else {
					assert.Equal(t, want, refs(&st), "turning shuffle off again keeps the moved order")
				}
			})
		}
	}
}

// TestClear covers that Clear removes each entry but the current one, whether that one is
// playing, paused or stopped. It does not reopen that entry or move its position. It empties a
// queue with no current entry.
func TestClear(t *testing.T) {
	t.Parallel()

	// playThird plays the third of five entries for 30 ms.
	playThird := func(t *testing.T, h *harness) {
		t.Helper()

		require.NoError(t, h.c.Play(t.Context(), items("a", "b", "c", "d", "e"), 2))
		h.play(t, 30)
	}

	// tests lists how each queue is set up and what Clear leaves.
	tests := []struct {
		setup    func(t *testing.T, h *harness)
		name     string
		current  string
		want     []string
		position time.Duration
		status   Status
		shuffle  bool
	}{
		{
			name:     "playing",
			setup:    playThird,
			want:     []string{"c"},
			current:  "c",
			position: 30 * time.Millisecond,
			status:   StatusPlaying,
		},
		{
			name: "paused",
			setup: func(t *testing.T, h *harness) {
				t.Helper()
				playThird(t, h)
				require.NoError(t, h.c.Pause(t.Context()))
			},
			want:     []string{"c"},
			current:  "c",
			position: 30 * time.Millisecond,
			status:   StatusPaused,
		},
		{
			name: "stopped",
			setup: func(t *testing.T, h *harness) {
				t.Helper()
				playThird(t, h)
				require.NoError(t, h.c.Stop(t.Context()))
			},
			want:    []string{"c"},
			current: "c",
			status:  StatusStopped,
		},
		{
			name: "shuffled",
			setup: func(t *testing.T, h *harness) {
				t.Helper()
				playThird(t, h)
				require.NoError(t, h.c.SetShuffle(t.Context(), true))
			},
			want:     []string{"c"},
			current:  "c",
			position: 30 * time.Millisecond,
			status:   StatusPlaying,
			shuffle:  true,
		},
		{
			name: "nothing current",
			setup: func(t *testing.T, h *harness) {
				t.Helper()
				require.NoError(t, h.c.Add(t.Context(), items("a", "b", "c", "d", "e")))
			},
			want:   []string{},
			status: StatusStopped,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			h := newHarness(t, uniform(1000, "a", "b", "c", "d", "e"))
			tt.setup(t, h)
			// The setup's last command may still open the entry to follow the current one.
			h.settle(t)

			opened, _ := h.opener.counts()

			require.NoError(t, h.c.Clear(ctx))

			st := h.settle(t)
			assert.Equal(t, tt.want, refs(&st))
			assert.Equal(t, tt.current, current(&st))
			assert.Equal(t, tt.status, st.Status)
			assert.Equal(t, tt.position, st.Position, "the position is kept")
			assert.Equal(t, tt.shuffle, st.Shuffle)

			reopened, _ := h.opener.counts()
			assert.Equal(t, opened, reopened, "the current entry is not reopened")
		})
	}
}

// TestReshuffle covers that Reshuffle shuffles the entries after the current one once. It keeps
// the played entries and the current one in place, and keeps the up next entries as a set. It
// leaves the shuffle mode and playback alone. With no current entry it shuffles everything.
func TestReshuffle(t *testing.T) {
	t.Parallel()

	queued := []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j"}
	frames := uniform(1000, queued...)

	// tests lists the shuffle mode, whether an entry plays, and how many entries stay in place.
	tests := []struct {
		name    string
		kept    int
		playing bool
		shuffle bool
	}{
		{name: "shuffle off", kept: 4, playing: true},
		{name: "shuffle on", kept: 4, playing: true, shuffle: true},
		{name: "nothing current", kept: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			h := newHarness(t, frames)
			require.NoError(t, h.c.SetShuffle(ctx, tt.shuffle))
			require.NoError(t, h.c.Add(ctx, items(queued...)))

			if tt.playing {
				st := h.settle(t)
				require.NoError(t, h.c.Jump(ctx, st.Queue[tt.kept-1].ID))
			}

			before := h.play(t, 30)
			order := refs(&before)

			require.NoError(t, h.c.Reshuffle(ctx))

			st := h.settle(t)
			got := refs(&st)
			assert.Equal(t, order[:tt.kept], got[:tt.kept], "played and current keep their places")
			assert.ElementsMatch(t, order[tt.kept:], got[tt.kept:], "the up next entries stay")
			assert.NotEqual(t, order[tt.kept:], got[tt.kept:], "the up next order changes")
			assert.Equal(t, tt.shuffle, st.Shuffle, "the shuffle mode is unchanged")
			assert.Equal(t, current(&before), current(&st))
			assert.Equal(t, before.Status, st.Status)
			assert.Equal(t, before.Position, st.Position)
		})
	}
}

// TestQueueEditsChangeWhatPlaysNext covers that Move, Reshuffle and Clear replace the track
// already opened to follow the current one, so the edited order is what plays.
func TestQueueEditsChangeWhatPlaysNext(t *testing.T) {
	t.Parallel()

	frames := uniform(1000, "b", "c", "d", "e", "f")
	frames["a"] = 100

	t.Run("move", func(t *testing.T) {
		t.Parallel()

		h := newHarness(t, frames)
		require.NoError(t, h.c.Play(t.Context(), items("a", "b", "c", "d"), 0))

		st := h.settle(t)
		require.Equal(t, st.Queue[1].ID, h.queuedNext(t))
		require.NoError(t, h.c.Move(t.Context(), st.Queue[3].ID, -2))
		assert.Equal(t, st.Queue[3].ID, h.queuedNext(t), "the moved entry is opened to follow")

		st = h.play(t, 150)
		assert.Equal(t, "d", current(&st))
		assert.Equal(t, []string{"a", "d", "b", "c"}, refs(&st))
	})

	t.Run("reshuffle", func(t *testing.T) {
		t.Parallel()

		h := newHarness(t, frames)
		require.NoError(t, h.c.Play(t.Context(), items("a", "b", "c", "d", "e", "f"), 0))
		require.NoError(t, h.c.Reshuffle(t.Context()))

		st, err := h.c.State(t.Context())
		require.NoError(t, err)

		next := st.Queue[1]
		require.NotEqual(t, "b", next.Item.Ref, "the seeded shuffle moves another entry up next")
		assert.Equal(t, next.ID, h.queuedNext(t), "the new entry up next is opened to follow")

		st = h.play(t, 150)
		assert.Equal(t, next.Item.Ref, current(&st))
	})

	t.Run("clear", func(t *testing.T) {
		t.Parallel()

		h := newHarness(t, frames)
		require.NoError(t, h.c.Play(t.Context(), items("a", "b"), 0))
		require.NotZero(t, h.queuedNext(t))
		require.NoError(t, h.c.Clear(t.Context()))
		assert.Zero(t, h.queuedNext(t), "nothing is opened to follow")

		st := h.play(t, 150)
		assert.Equal(t, StatusStopped, st.Status, "the cleared next entry does not play")
		assert.Empty(t, current(&st))
		assert.Equal(t, []string{"a"}, refs(&st))
	})
}

// TestPlayNext covers items added to play next. While the first of three plays, they follow it
// in the order given, playback goes on, and the first of them is opened to follow. They then play
// in that order. With nothing current they play first, and nothing starts.
func TestPlayNext(t *testing.T) {
	t.Parallel()

	frames := uniform(1000, "b", "c", "x", "y")
	frames["a"] = 100

	t.Run("while playing", func(t *testing.T) {
		t.Parallel()

		h := newHarness(t, frames)
		require.NoError(t, h.c.Play(t.Context(), items("a", "b", "c"), 0))
		h.play(t, 30)

		require.NoError(t, h.c.PlayNext(t.Context(), items("x", "y")))

		st := h.settle(t)
		assert.Equal(t, []string{"a", "x", "y", "b", "c"}, refs(&st))
		assert.Equal(t, "a", current(&st), "the current entry stays current")
		assert.Equal(t, StatusPlaying, st.Status)
		assert.Equal(t, 30*time.Millisecond, st.Position, "playback is not interrupted")
		assert.Equal(t, st.Queue[1].ID, h.queuedNext(t), "the first item is opened to follow")

		st = h.play(t, 120)
		assert.Equal(t, "x", current(&st))
	})

	t.Run("nothing current", func(t *testing.T) {
		t.Parallel()

		h := newHarness(t, frames)
		require.NoError(t, h.c.PlayNext(t.Context(), items("x")))

		st := h.settle(t)
		assert.Equal(t, []string{"x"}, refs(&st))
		assert.Equal(t, StatusStopped, st.Status, "adding starts nothing")
	})
}

// TestQueueEditsPublish covers that Move, Clear and Reshuffle each publish a newer snapshot with
// the edited queue, which is what subscribers such as the resume saver receive.
func TestQueueEditsPublish(t *testing.T) {
	t.Parallel()

	// tests lists each edit, made while the first of eight entries plays.
	tests := []struct {
		edit func(ctx context.Context, c *Controller, st *State) error
		name string
	}{
		{
			name: "move",
			edit: func(ctx context.Context, c *Controller, st *State) error {
				return c.Move(ctx, st.Queue[5].ID, -2)
			},
		},
		{
			name: "clear",
			edit: func(ctx context.Context, c *Controller, _ *State) error { return c.Clear(ctx) },
		},
		{
			name: "reshuffle",
			edit: func(ctx context.Context, c *Controller, _ *State) error { return c.Reshuffle(ctx) },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			queued := []string{"a", "b", "c", "d", "e", "f", "g", "h"}
			h := newHarness(t, uniform(1000, queued...))
			require.NoError(t, h.c.Play(ctx, items(queued...), 0))
			// The opens' results publish too, so let them come before the subscription is read.
			h.settle(t)

			states, err := h.c.Subscribe(ctx)
			require.NoError(t, err)

			before := <-states
			require.NoError(t, tt.edit(ctx, h.c, &before))

			// The controller replies before it publishes, and a read waits for both.
			latest, err := h.c.State(ctx)
			require.NoError(t, err)

			after := <-states
			assert.Greater(t, after.Version, before.Version)
			assert.NotEqual(t, refs(&before), refs(&after), "the snapshot carries the edit")
			assert.Equal(t, refs(&latest), refs(&after))
		})
	}
}

// TestRemoveEntries covers removing the entries the user picked in one command. The others stay in
// their order, and an ID the queue no longer holds is passed over. When the current entry is among
// them, it goes last, so the entry after it that stays plays. When none follows, playback stops.
func TestRemoveEntries(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		want    []string
		current string
		picked  []int
		start   int
		status  Status
	}{
		{
			name: "current entry kept", start: 0, picked: []int{1, 2}, want: []string{"a", "d"}, current: "a",
			status: StatusPlaying,
		},
		{
			name: "current entry picked", start: 1, picked: []int{1, 2}, want: []string{"a", "d"}, current: "d",
			status: StatusPlaying,
		},
		{
			name: "every entry after it picked", start: 2, picked: []int{2, 3}, want: []string{"a", "b"}, current: "",
			status: StatusStopped,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			h := newHarness(t, uniform(1000, "a", "b", "c", "d"))

			require.NoError(t, h.c.Play(ctx, items("a", "b", "c", "d"), tt.start))

			st := h.settle(t)
			ids := []uint64{9999}

			for _, at := range tt.picked {
				ids = append(ids, st.Queue[at].ID)
			}

			require.NoError(t, h.c.RemoveEntries(ctx, ids))

			st = h.settle(t)
			assert.Equal(t, tt.want, refs(&st))
			assert.Equal(t, tt.current, current(&st))
			assert.Equal(t, tt.status, st.Status)
		})
	}
}

// TestRemoveSource covers removing a removed source's entries in one command. Entries of other
// sources stay in their order. When the current entry is the source's, it goes last, so the
// entry of another source after it plays. When none follows, playback stops.
func TestRemoveSource(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		want    []string
		current string
		start   int
		status  Status
	}{
		{name: "current entry the source's", start: 1, want: []string{"a", "c"}, current: "c", status: StatusPlaying},
		{name: "current entry another's", start: 2, want: []string{"a", "c"}, current: "c", status: StatusPlaying},
		{name: "last entry the source's", start: 3, want: []string{"a", "c"}, current: "", status: StatusStopped},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			h := newHarness(t, uniform(1000, "a", "b", "c", "d"))
			queued := items("a", "b", "c", "d")
			queued[1].Source, queued[3].Source = "gone", "gone"

			require.NoError(t, h.c.Play(ctx, queued, tt.start))
			h.settle(t)
			require.NoError(t, h.c.RemoveSource(ctx, "gone"))

			st := h.settle(t)
			assert.Equal(t, tt.want, refs(&st))
			assert.Equal(t, tt.current, current(&st))
			assert.Equal(t, tt.status, st.Status)
		})
	}
}
