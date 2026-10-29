// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package resume

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// forgotten is the source key the Forget tests drop.
const forgotten = "plex:3"

// queued returns a queue item from source, named title.
//
// Parameters:
//   - source: the item's source key.
//   - title: the item's title, which is also its ref.
//
// Returns:
//   - playback.Item: the item.
func queued(source, title string) playback.Item {
	return playback.Item{Source: source, Ref: title, Title: title, Artist: "", Album: "", Year: 0, Duration: 0}
}

// fiveQueued returns a queue of five items in added order: a, then b and c from plex:3, the
// source the Forget tests drop, then d and e.
//
// Returns:
//   - []playback.Item: the items.
func fiveQueued() []playback.Item {
	return []playback.Item{
		queued("local", "a"), queued(forgotten, "b"), queued(forgotten, "c"), queued("local", "d"),
		queued("subsonic:1", "e"),
	}
}

// titles returns the titles of items, in order.
//
// Parameters:
//   - items: the items.
//
// Returns:
//   - []string: the titles, empty for no items.
func titles(items []playback.Item) []string {
	out := make([]string, 0, len(items))

	for i := range items {
		out = append(out, items[i].Title)
	}

	return out
}

// TestWithout covers dropping one source's entries:
//   - the kept entries and the play order are remapped.
//   - the current entry is kept with its position when it comes before, between or after the
//     dropped ones.
//   - a dropped current entry hands over to the next kept entry in play order from its start,
//     wrapping only when the queue repeats.
func TestWithout(t *testing.T) {
	t.Parallel()

	// tests lists each saved state and what dropping the source plex:3 leaves of it.
	tests := []struct {
		// name names the case.
		name string
		// items are the saved entries, in added order.
		items []playback.Item
		// wantItems are the titles of the kept entries, in added order.
		wantItems []string
		// order is the saved play order.
		order []int
		// wantOrder is the kept play order.
		wantOrder []int
		// current is the saved current entry.
		current int
		// wantCurrent is the kept current entry.
		wantCurrent int
		// wantPosition is the kept position, from a saved position of one minute.
		wantPosition time.Duration
		// repeat is the saved repeat mode.
		repeat playback.Repeat
	}{
		{
			name: "current before the dropped entries", items: fiveQueued(), order: []int{0, 1, 2, 3, 4},
			current: 0, repeat: playback.RepeatOff,
			wantItems: []string{"a", "d", "e"}, wantOrder: []int{0, 1, 2}, wantCurrent: 0, wantPosition: time.Minute,
		},
		{
			name: "current at a dropped entry", items: fiveQueued(), order: []int{0, 1, 2, 3, 4},
			current: 1, repeat: playback.RepeatOff,
			wantItems: []string{"a", "d", "e"}, wantOrder: []int{0, 1, 2}, wantCurrent: 1, wantPosition: 0,
		},
		{
			name: "current after the dropped entries", items: fiveQueued(), order: []int{0, 1, 2, 3, 4},
			current: 4, repeat: playback.RepeatOff,
			wantItems: []string{"a", "d", "e"}, wantOrder: []int{0, 1, 2}, wantCurrent: 2, wantPosition: time.Minute,
		},
		{
			name: "shuffled, current dropped", items: fiveQueued(), order: []int{4, 2, 0, 3, 1},
			current: 2, repeat: playback.RepeatOff,
			wantItems: []string{"a", "d", "e"}, wantOrder: []int{2, 0, 1}, wantCurrent: 0, wantPosition: 0,
		},
		{
			name: "last entry dropped", items: fiveQueued()[:3], order: []int{0, 1, 2},
			current: 2, repeat: playback.RepeatOff,
			wantItems: []string{"a"}, wantOrder: []int{0}, wantCurrent: -1, wantPosition: 0,
		},
		{
			name: "last entry dropped while repeating", items: fiveQueued()[:3], order: []int{0, 1, 2},
			current: 2, repeat: playback.RepeatAll,
			wantItems: []string{"a"}, wantOrder: []int{0}, wantCurrent: 0, wantPosition: 0,
		},
		{
			name: "no current entry", items: fiveQueued(), order: []int{0, 1, 2, 3, 4},
			current: -1, repeat: playback.RepeatAll,
			wantItems: []string{"a", "d", "e"}, wantOrder: []int{0, 1, 2}, wantCurrent: -1, wantPosition: 0,
		},
		{
			name: "every entry dropped", items: fiveQueued()[1:3], order: []int{1, 0},
			current: 0, repeat: playback.RepeatAll,
			wantItems: []string{}, wantOrder: []int{}, wantCurrent: -1, wantPosition: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			saved := playback.Saved{
				Items: tt.items, Order: tt.order, Current: tt.current, Position: time.Minute, Volume: 0.5,
				Repeat: tt.repeat, Shuffle: true,
			}

			kept, ok := without(&saved, forgotten)
			require.True(t, ok)
			assert.Equal(t, tt.wantItems, titles(kept.Items))
			assert.Equal(t, tt.wantOrder, kept.Order)
			assert.Equal(t, tt.wantCurrent, kept.Current)
			assert.Equal(t, tt.wantPosition, kept.Position)
			assert.InDelta(t, 0.5, kept.Volume, 0, "the transport settings stay")
			assert.Equal(t, tt.repeat, kept.Repeat)
			assert.True(t, kept.Shuffle)
		})
	}
}

// TestWithoutNothingToDrop covers a queue without entries from the source, which comes back as
// it is.
func TestWithoutNothingToDrop(t *testing.T) {
	t.Parallel()

	saved := playback.Saved{
		Items: fiveQueued(), Order: []int{4, 3, 2, 1, 0}, Current: 1, Position: time.Minute, Volume: 1,
		Repeat: playback.RepeatOff, Shuffle: true,
	}

	kept, ok := without(&saved, "jellyfin:5")
	assert.False(t, ok)
	assert.Equal(t, saved, kept)
}

// TestForget covers dropping a source's entries from the saved queue, which keeps the rest and
// the current entry. A store without them is left unwritten. A closed store fails.
func TestForget(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := openStore(t)

	require.NoError(t, Forget(ctx, db, forgotten))

	var states int
	require.NoError(t, db.Read().QueryRowContext(ctx, "SELECT count(*) FROM player_state").Scan(&states))
	assert.Zero(t, states, "a queue without the source is not saved again")

	saved := playback.Saved{
		Items: fiveQueued(), Order: []int{0, 1, 2, 3, 4}, Current: 3, Position: time.Minute, Volume: 0.4,
		Repeat: playback.RepeatOne, Shuffle: false,
	}
	require.NoError(t, Save(ctx, db, &saved))

	require.NoError(t, Forget(ctx, db, forgotten))

	loaded, err := Load(ctx, db)
	require.NoError(t, err)
	assert.Equal(t, playback.Saved{
		Items:   []playback.Item{queued("local", "a"), queued("local", "d"), queued("subsonic:1", "e")},
		Order:   []int{0, 1, 2},
		Current: 1, Position: time.Minute, Volume: 0.4, Repeat: playback.RepeatOne, Shuffle: false,
	}, loaded)

	require.NoError(t, db.Close())
	require.Error(t, Forget(ctx, db, forgotten))
}
