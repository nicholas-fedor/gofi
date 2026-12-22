// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package resume

import (
	"context"
	"database/sql"
	"math/rand/v2"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/audiotest"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/open"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// openStore opens a store in a temporary directory and closes it when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *store.Store: the database.
func openStore(t *testing.T) *store.Store {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, db.Close()) })

	return db
}

// player runs a controller on the audio fixtures with a fake device.
type player struct {
	ctrl *playback.Controller
	sink *audiotest.Sink
}

// newPlayer starts a controller backed by the local source and a fake sink, and stops it when the
// test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *player: the player.
func newPlayer(t *testing.T) *player {
	t.Helper()

	eng, sink := audiotest.OpenEngine(t, output.DefaultSampleRate, 4096)

	registry := source.NewRegistry()
	registry.Register(source.LocalKey, source.Player{Open: &local.Source{}})

	ctrl := playback.New(sink, eng, open.New(registry, nil, nil), playback.Options{
		Rand: rand.New(rand.NewPCG(3, 4)),
		Tick: time.Hour,
	})

	ctx, cancel := context.WithCancel(t.Context())

	var wg sync.WaitGroup

	wg.Go(func() { assert.NoError(t, ctrl.Run(ctx)) })
	t.Cleanup(func() {
		cancel()
		wg.Wait()
	})

	return &player{ctrl: ctrl, sink: sink}
}

// fixtures returns a local queue item for each file name in the audio package testdata.
//
// Parameters:
//   - t: the test.
//   - names: the files' names.
//
// Returns:
//   - []queue.Item: the items.
func fixtures(t *testing.T, names ...string) []queue.Item {
	t.Helper()

	items := make([]queue.Item, 0, len(names))

	for _, name := range names {
		path, err := filepath.Abs(filepath.Join("..", "..", "audio", "testdata", name))
		require.NoError(t, err)
		require.FileExists(t, path)

		items = append(items, queue.ItemOf(local.FileTrack(path)))
	}

	return items
}

// refs returns the base names of the queue entries in play order.
//
// Parameters:
//   - st: the state.
//
// Returns:
//   - []string: the names.
func refs(st *playback.State) []string {
	out := make([]string, 0, len(st.Queue))
	for _, e := range st.Queue {
		out = append(out, filepath.Base(e.Item.Ref))
	}

	return out
}

// current returns the base name of the entry being heard, or "" when none.
//
// Parameters:
//   - st: the state.
//
// Returns:
//   - string: the name, or empty.
func current(st *playback.State) string {
	if i := st.Index(); i >= 0 {
		return filepath.Base(st.Queue[i].Item.Ref)
	}

	return ""
}

// TestRestoreContinuesWhereSaved covers a full save and restore across two controllers. The
// shuffled order, current entry, position, repeat, shuffle, and volume survive, and playback
// resumes at the saved spot.
func TestRestoreContinuesWhereSaved(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := openStore(t)
	items := fixtures(t, "s16-44k-stereo.flac", "vorbis-44k.ogg", "s16-44k.wav", "vbr-art.mp3")

	first := newPlayer(t)
	require.NoError(t, first.ctrl.Play(ctx, items, 1))
	require.NoError(t, first.ctrl.SetShuffle(ctx, true))
	require.NoError(t, first.ctrl.SetRepeat(ctx, queue.RepeatOne))
	require.NoError(t, first.ctrl.SetVolume(ctx, 0.3))
	require.NoError(t, first.ctrl.Seek(ctx, 200*time.Millisecond))

	before, err := first.ctrl.State(ctx)
	require.NoError(t, err)

	saved := before.Saved()
	require.NoError(t, saveQueue(ctx, db, &saved))

	loaded, err := load(ctx, db)
	require.NoError(t, err)

	second := newPlayer(t)
	require.NoError(t, second.ctrl.Restore(ctx, &loaded))

	after, err := second.ctrl.State(ctx)
	require.NoError(t, err)
	assert.Equal(t, refs(&before), refs(&after), "the shuffled play order survives")
	assert.Equal(t, current(&before), current(&after))
	assert.Equal(t, 200*time.Millisecond, after.Position)
	assert.Equal(t, playback.StatusStopped, after.Status, "a restored queue waits for resume")
	assert.True(t, after.Shuffle)
	assert.Equal(t, queue.RepeatOne, after.Repeat)
	assert.InDelta(t, 0.3, after.Volume, 0, "the volume survives")
	assert.InDelta(t, after.OutputVolume(), second.sink.Volume(), 0, "the output plays at it")

	require.NoError(t, second.ctrl.Resume(ctx))

	resumed, err := second.ctrl.State(ctx)
	require.NoError(t, err)
	assert.Equal(t, playback.StatusPlaying, resumed.Status)
	assert.Equal(t, current(&before), current(&resumed))
	assert.Equal(t, 200*time.Millisecond, resumed.Position, "playback continues at the saved spot")

	require.NoError(t, second.ctrl.SetShuffle(ctx, false))

	unshuffled, err := second.ctrl.State(ctx)
	require.NoError(t, err)
	assert.Equal(t, []string{
		"s16-44k-stereo.flac", "vorbis-44k.ogg", "s16-44k.wav", "vbr-art.mp3",
	}, refs(&unshuffled), "turning shuffle off returns to the added order")
}

// TestRestoreKeepsArrangedOrder covers that a play order arranged by hand with shuffle off is the
// same after a save and restore, with shuffle still off.
func TestRestoreKeepsArrangedOrder(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := openStore(t)
	items := fixtures(t, "s16-44k-stereo.flac", "vorbis-44k.ogg", "s16-44k.wav", "vbr-art.mp3")

	first := newPlayer(t)
	require.NoError(t, first.ctrl.Play(ctx, items, 0))

	st, err := first.ctrl.State(ctx)
	require.NoError(t, err)
	require.NoError(t, first.ctrl.Move(ctx, st.Queue[3].ID, -2))

	before, err := first.ctrl.State(ctx)
	require.NoError(t, err)
	require.Equal(t, []string{
		"s16-44k-stereo.flac", "vbr-art.mp3", "vorbis-44k.ogg", "s16-44k.wav",
	}, refs(&before))

	saved := before.Saved()
	require.NoError(t, saveQueue(ctx, db, &saved))

	loaded, err := load(ctx, db)
	require.NoError(t, err)

	second := newPlayer(t)
	require.NoError(t, second.ctrl.Restore(ctx, &loaded))

	after, err := second.ctrl.State(ctx)
	require.NoError(t, err)
	assert.Equal(t, refs(&before), refs(&after), "the arranged order survives")
	assert.Equal(t, current(&before), current(&after))
	assert.False(t, after.Shuffle)
}

// TestChanged covers which differences are saved at once. A new queue version, the current entry,
// the transport, and the player settings are, but not the position alone.
func TestChanged(t *testing.T) {
	t.Parallel()

	queued := []queue.Entry{
		{ID: 1, Item: queue.Item{Source: "local", Ref: "a"}},
		{ID: 2, Item: queue.Item{Source: "local", Ref: "b"}},
		{ID: 3, Item: queue.Item{Source: "local", Ref: "c"}},
	}
	base := playback.State{
		Queue:        queued,
		QueueVersion: 1,
		Current:      1,
		Position:     time.Second,
		Volume:       1,
		Status:       playback.StatusPlaying,
	}

	// tests lists a change to base and whether it is saved at once.
	tests := []struct {
		edit func(st *playback.State)
		name string
		want bool
	}{
		{name: "position", edit: func(st *playback.State) { st.Position, st.Version = time.Minute, 9 }},
		{name: "queue", edit: func(st *playback.State) { st.Queue, st.QueueVersion = queued[:1], 2 }, want: true},
		{name: "current", edit: func(st *playback.State) { st.Current = 2 }, want: true},
		{name: "status", edit: func(st *playback.State) { st.Status = playback.StatusPaused }, want: true},
		{name: "volume", edit: func(st *playback.State) { st.Volume = 0.5 }, want: true},
		{name: "repeat", edit: func(st *playback.State) { st.Repeat = queue.RepeatAll }, want: true},
		{name: "shuffle", edit: func(st *playback.State) { st.Shuffle = true }, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			next := base
			tt.edit(&next)

			assert.Equal(t, tt.want, changed(&base, &next))
		})
	}
}

// TestSaverSavesPositionAlone covers saves of the position, the current entry, and the player
// settings. They write the player state and leave the saved queue as it is. A change to the queue
// writes it again.
func TestSaverSavesPositionAlone(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := openStore(t)
	follower := saver{db: db}

	state := playback.State{
		Queue: []queue.Entry{
			{ID: 1, Item: queue.Item{Source: "local", Ref: "/a.flac", Title: "A"}},
			{ID: 2, Item: queue.Item{Source: "local", Ref: "/b.flac", Title: "B"}},
		},
		QueueVersion: 1, Current: 2, Position: time.Second, Volume: 1, Status: playback.StatusPlaying,
	}
	require.NoError(t, follower.save(ctx, &state))
	follower.last = state

	// A title written past the saver shows whether the next save rewrites the queue.
	mark := func() {
		require.NoError(t, db.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, "UPDATE queue SET title = 'marked'")

			return err
		}))
	}

	mark()

	moved := state
	moved.Position = time.Minute
	require.NoError(t, follower.save(ctx, &moved))
	follower.last = moved

	loaded, err := load(ctx, db)
	require.NoError(t, err)
	assert.Equal(t, time.Minute, loaded.Position)
	assert.Equal(t, 1, loaded.Current)
	assert.Equal(t, "marked", loaded.Items[0].Title, "the queue is not written again")

	turned := moved
	turned.Current, turned.Volume, turned.Repeat = 1, 0.5, queue.RepeatAll
	require.NoError(t, follower.save(ctx, &turned))
	follower.last = turned

	loaded, err = load(ctx, db)
	require.NoError(t, err)
	assert.Equal(t, 0, loaded.Current)
	assert.InDelta(t, 0.5, loaded.Volume, 0)
	assert.Equal(t, queue.RepeatAll, loaded.Repeat)
	assert.Equal(t, "marked", loaded.Items[0].Title, "a new track or volume does not write the queue again")

	added := turned
	added.Queue = append(slices.Clone(moved.Queue), queue.Entry{ID: 3, Item: queue.Item{Ref: "/c.flac"}})
	added.QueueVersion = 2
	require.NoError(t, follower.save(ctx, &added))

	loaded, err = load(ctx, db)
	require.NoError(t, err)
	assert.Len(t, loaded.Items, 3)
	assert.Equal(t, "A", loaded.Items[0].Title, "a changed queue is written again")
}

// TestAddedIndex covers the current entry's index in added order matching what Saved records in a
// shuffled play order, and no current entry.
func TestAddedIndex(t *testing.T) {
	t.Parallel()

	state := playback.State{Queue: []queue.Entry{{ID: 7}, {ID: 2}, {ID: 9}, {ID: 4}}}

	for _, current := range []uint64{7, 2, 9, 4, 0, 5} {
		state.Current = current

		saved := state.Saved()
		assert.Equal(t, saved.Current, addedIndex(&state), "current %d", current)
	}
}

// TestRestoreRejectsBadOrder covers that Restore falls back to the added order for an invalid
// play order. It also drops an out-of-range current entry and clamps the volume.
func TestRestoreRejectsBadOrder(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	p := newPlayer(t)
	saved := queue.Saved{
		Items:   fixtures(t, "s16-44k.wav", "vorbis-44k.ogg"),
		Order:   []int{1, 1},
		Current: 5,
		Volume:  2,
	}

	require.NoError(t, p.ctrl.Restore(ctx, &saved))

	st, err := p.ctrl.State(ctx)
	require.NoError(t, err)
	assert.Equal(
		t,
		[]string{"s16-44k.wav", "vorbis-44k.ogg"},
		refs(&st),
		"falls back to added order",
	)
	assert.Empty(t, current(&st), "an out-of-range current entry is dropped")
	assert.InDelta(t, 1.0, st.Volume, 0, "volume is clamped")
}

// TestRunCanceledFirst covers a saver whose context ends before it subscribes, such as at a
// shutdown during startup. A controller that still runs has its state saved once. A controller that
// has stopped has nothing left to save, which is no failure.
func TestRunCanceledFirst(t *testing.T) {
	t.Parallel()

	t.Run("running", func(t *testing.T) {
		t.Parallel()

		db := openStore(t)
		p := newPlayer(t)
		items := fixtures(t, "s16-44k.wav", "vorbis-44k.ogg")
		require.NoError(t, p.ctrl.Play(t.Context(), items, 1))

		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		require.NoError(t, run(ctx, p.ctrl, db, time.Hour))

		loaded, err := load(t.Context(), db)
		require.NoError(t, err)
		assert.Equal(t, items, loaded.Items)
	})

	t.Run("stopped", func(t *testing.T) {
		t.Parallel()

		eng, sink := audiotest.OpenEngine(t, output.DefaultSampleRate, 4096)
		ctrl := playback.New(sink, eng,
			open.New(source.NewRegistry(), nil, nil), playback.Options{Rand: nil, Tick: time.Hour})

		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		require.NoError(t, ctrl.Run(ctx))

		require.NoError(t, run(ctx, ctrl, openStore(t), time.Hour))
	})
}

// TestRunSavesOnExit covers that Run saves the queue when its context is canceled, even though the
// save interval has not elapsed.
func TestRunSavesOnExit(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	p := newPlayer(t)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)

	go func() { done <- run(ctx, p.ctrl, db, time.Hour) }()

	items := fixtures(t, "s16-44k.wav", "vorbis-44k.ogg")
	require.NoError(t, p.ctrl.Play(t.Context(), items, 1))
	require.NoError(t, p.ctrl.Pause(t.Context()))

	cancel()
	require.NoError(t, <-done)

	loaded, err := load(t.Context(), db)
	require.NoError(t, err)
	assert.Equal(t, items, loaded.Items)
	assert.Equal(t, 1, loaded.Current)
}

// TestRestore covers loading the saved queue into a controller, stopped at the saved entry. It also
// covers an empty store, which restores an empty queue.
func TestRestore(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := openStore(t)
	items := fixtures(t, "s16-44k.wav", "vorbis-44k.ogg")

	empty := newPlayer(t)
	require.NoError(t, Restore(ctx, empty.ctrl, db))

	none, err := empty.ctrl.State(ctx)
	require.NoError(t, err)
	assert.Empty(t, none.Queue)

	first := newPlayer(t)
	require.NoError(t, first.ctrl.Play(ctx, items, 1))
	require.NoError(t, first.ctrl.Pause(ctx))

	before, err := first.ctrl.State(ctx)
	require.NoError(t, err)

	saved := before.Saved()
	require.NoError(t, saveQueue(ctx, db, &saved))

	second := newPlayer(t)
	require.NoError(t, Restore(ctx, second.ctrl, db))

	after, err := second.ctrl.State(ctx)
	require.NoError(t, err)
	assert.Equal(t, refs(&before), refs(&after))
	assert.Equal(t, current(&before), current(&after))
	assert.Equal(t, playback.StatusStopped, after.Status)
}

// TestRestoreLoadFailure covers a store that cannot be read, which restores nothing.
func TestRestoreLoadFailure(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	p := newPlayer(t)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	require.Error(t, Restore(ctx, p.ctrl, db))
}

// TestFollow covers saving the queue on the way out, and logging nothing when the saves succeed.
func TestFollow(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	p := newPlayer(t)

	var out strings.Builder

	log := zerolog.New(&out)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})

	go func() {
		defer close(done)

		Follow(ctx, p.ctrl, db, &log)
	}()

	items := fixtures(t, "s16-44k.wav", "vorbis-44k.ogg")
	require.NoError(t, p.ctrl.Play(t.Context(), items, 1))
	require.NoError(t, p.ctrl.Pause(t.Context()))

	cancel()
	<-done

	loaded, err := load(t.Context(), db)
	require.NoError(t, err)
	assert.Equal(t, items, loaded.Items)
	assert.Empty(t, out.String())
}
