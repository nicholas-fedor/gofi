// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package resume

import (
	"context"
	"database/sql"
	"math/rand/v2"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/audiotest"
	"github.com/nicholas-fedor/gofi/internal/audio/engine"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/open"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// openStore opens a store in a temporary directory and closes it when the test ends.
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

// newPlayer starts a controller backed by the local source and a fake sink, and stops it when
// the test ends.
func newPlayer(t *testing.T) *player {
	t.Helper()

	eng := engine.NewEngine(output.DefaultSampleRate)
	sink := audiotest.NewSink(eng, output.DefaultSampleRate, 4096)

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

// fixtures returns local queue items for the named files in the audio package testdata.
func fixtures(t *testing.T, names ...string) []playback.Item {
	t.Helper()

	items := make([]playback.Item, 0, len(names))

	for _, name := range names {
		path, err := filepath.Abs(filepath.Join("..", "..", "audio", "testdata", name))
		require.NoError(t, err)
		require.FileExists(t, path)

		items = append(items, local.Item(path))
	}

	return items
}

// refs returns the base names of the queue entries in play order.
func refs(st *playback.State) []string {
	out := make([]string, 0, len(st.Queue))
	for _, e := range st.Queue {
		out = append(out, filepath.Base(e.Item.Ref))
	}

	return out
}

// current returns the base name of the entry being heard, or "" when none.
func current(st *playback.State) string {
	if i := st.Index(); i >= 0 {
		return filepath.Base(st.Queue[i].Item.Ref)
	}

	return ""
}

// TestSaveLoadRoundTrip covers that Load returns exactly what Save wrote, including:
//   - non-UTF-8 refs.
//   - a track's format.
//   - the refs of the albums local and server tracks belong to.
//   - the playlist a server track was queued from.
//   - where a track sits on its album.
//   - gain data with every value given and with some missing.
//   - every player setting.
//
// It also covers that a second Save replaces the first queue.
func TestSaveLoadRoundTrip(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	saved := playback.Saved{
		Items: []playback.Item{
			{
				Source:   "local",
				Ref:      "/music/a.flac",
				Title:    "a",
				Artist:   "Air",
				Album:    "Moon Safari",
				AlbumRef: "Air\x1fMoon Safari",
				Format:   audio.Format{Codec: "FLAC", BitDepth: 24, SampleRate: 96000, Bitrate: 4608},
				Gain: audio.Gain{
					TrackGain: -7.1, TrackPeak: 0.98, AlbumGain: -6.5, AlbumPeak: 1,
					TrackGainKnown: true, TrackPeakKnown: true, AlbumGainKnown: true, AlbumPeakKnown: true,
				},
				Year:     1998,
				Number:   4,
				Duration: 5*time.Minute + 7*time.Second,
			},
			{Source: "local", Ref: "/music/\xff\xfe-not-utf8.flac", Title: "b"},
			{
				Source: "subsonic:3", Ref: "song-9", Title: "d", AlbumRef: "al-42", Disc: 2, Number: 3,
				From: catalog.Origin{Source: "subsonic:3", Ref: "pl-7"}, TrackCount: 9, Gain: audio.Gain{AlbumGain: 0, AlbumGainKnown: true},
			},
			{Source: "radio", Ref: "station-7", Title: "c", Format: audio.Format{Codec: "MP3", Bitrate: 128}},
		},
		Order:    []int{2, 0, 3, 1},
		Current:  1,
		Position: 83 * time.Second,
		Volume:   0.4,
		Repeat:   playback.RepeatAll,
		Shuffle:  true,
	}

	require.NoError(t, Save(t.Context(), db, &saved))

	loaded, err := Load(t.Context(), db)
	require.NoError(t, err)
	assert.Equal(t, saved, loaded)

	saved.Items, saved.Order, saved.Current = saved.Items[:1], []int{0}, 0
	require.NoError(t, Save(t.Context(), db, &saved), "saving again replaces the queue")

	loaded, err = Load(t.Context(), db)
	require.NoError(t, err)
	assert.Equal(t, saved, loaded)
}

// TestLoadEmpty covers that Load on an empty store returns an empty queue with no current entry
// and full volume.
func TestLoadEmpty(t *testing.T) {
	t.Parallel()

	loaded, err := Load(t.Context(), openStore(t))
	require.NoError(t, err)
	assert.Equal(t, playback.Saved{Current: -1, Volume: 1, Order: []int{}}, loaded)
}

// TestLoadFrom covers the reader LoadFrom returns, which reads the saved state as Load does.
func TestLoadFrom(t *testing.T) {
	t.Parallel()

	db := openStore(t)

	want, err := Load(t.Context(), db)
	require.NoError(t, err)

	got, err := LoadFrom(db)(t.Context())
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

// TestRestoreContinuesWhereSaved covers a full save and restore across two controllers. The
// shuffled order, current entry, position, repeat, shuffle and volume survive. Playback resumes
// at the saved spot.
func TestRestoreContinuesWhereSaved(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := openStore(t)
	items := fixtures(t, "s16-44k-stereo.flac", "vorbis-44k.ogg", "s16-44k.wav", "vbr-art.mp3")

	first := newPlayer(t)
	require.NoError(t, first.ctrl.Play(ctx, items, 1))
	require.NoError(t, first.ctrl.SetShuffle(ctx, true))
	require.NoError(t, first.ctrl.SetRepeat(ctx, playback.RepeatOne))
	require.NoError(t, first.ctrl.SetVolume(ctx, 0.3))
	require.NoError(t, first.ctrl.Seek(ctx, 200*time.Millisecond))

	before, err := first.ctrl.State(ctx)
	require.NoError(t, err)

	saved := before.Saved()
	require.NoError(t, Save(ctx, db, &saved))

	loaded, err := Load(ctx, db)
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
	assert.Equal(t, playback.RepeatOne, after.Repeat)
	assert.InDelta(t, 0.3, second.sink.Volume(), 0)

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

// TestRestoreKeepsArrangedOrder covers that a play order arranged by hand with shuffle off
// survives a save and restore, and stays unshuffled.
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
	require.NoError(t, Save(ctx, db, &saved))

	loaded, err := Load(ctx, db)
	require.NoError(t, err)

	second := newPlayer(t)
	require.NoError(t, second.ctrl.Restore(ctx, &loaded))

	after, err := second.ctrl.State(ctx)
	require.NoError(t, err)
	assert.Equal(t, refs(&before), refs(&after), "the arranged order survives")
	assert.Equal(t, current(&before), current(&after))
	assert.False(t, after.Shuffle)
}

// TestChanged covers which differences are saved at once: a new queue version, the current
// entry, the transport and the player settings. The position alone is not.
func TestChanged(t *testing.T) {
	t.Parallel()

	queue := []playback.Entry{
		{ID: 1, Item: playback.Item{Source: "local", Ref: "a"}},
		{ID: 2, Item: playback.Item{Source: "local", Ref: "b"}},
		{ID: 3, Item: playback.Item{Source: "local", Ref: "c"}},
	}
	base := playback.State{
		Queue:        queue,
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
		{name: "queue", edit: func(st *playback.State) { st.Queue, st.QueueVersion = queue[:1], 2 }, want: true},
		{name: "current", edit: func(st *playback.State) { st.Current = 2 }, want: true},
		{name: "status", edit: func(st *playback.State) { st.Status = playback.StatusPaused }, want: true},
		{name: "volume", edit: func(st *playback.State) { st.Volume = 0.5 }, want: true},
		{name: "repeat", edit: func(st *playback.State) { st.Repeat = playback.RepeatAll }, want: true},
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

// TestSaverSavesPositionAlone covers saves of the position, the current entry and the player
// settings. They write the player state and leave the saved queue as it is. A change to the
// queue writes it again.
func TestSaverSavesPositionAlone(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := openStore(t)
	follower := saver{db: db}

	state := playback.State{
		Queue: []playback.Entry{
			{ID: 1, Item: playback.Item{Source: "local", Ref: "/a.flac", Title: "A"}},
			{ID: 2, Item: playback.Item{Source: "local", Ref: "/b.flac", Title: "B"}},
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

	loaded, err := Load(ctx, db)
	require.NoError(t, err)
	assert.Equal(t, time.Minute, loaded.Position)
	assert.Equal(t, 1, loaded.Current)
	assert.Equal(t, "marked", loaded.Items[0].Title, "the queue is not written again")

	turned := moved
	turned.Current, turned.Volume, turned.Repeat = 1, 0.5, playback.RepeatAll
	require.NoError(t, follower.save(ctx, &turned))
	follower.last = turned

	loaded, err = Load(ctx, db)
	require.NoError(t, err)
	assert.Equal(t, 0, loaded.Current)
	assert.InDelta(t, 0.5, loaded.Volume, 0)
	assert.Equal(t, playback.RepeatAll, loaded.Repeat)
	assert.Equal(t, "marked", loaded.Items[0].Title, "a new track or volume does not write the queue again")

	added := turned
	added.Queue = append(slices.Clone(moved.Queue), playback.Entry{ID: 3, Item: playback.Item{Ref: "/c.flac"}})
	added.QueueVersion = 2
	require.NoError(t, follower.save(ctx, &added))

	loaded, err = Load(ctx, db)
	require.NoError(t, err)
	assert.Len(t, loaded.Items, 3)
	assert.Equal(t, "A", loaded.Items[0].Title, "a changed queue is written again")
}

// TestAddedIndex covers the current entry's index in added order matching what Saved records in
// a shuffled play order. It also covers no current entry.
func TestAddedIndex(t *testing.T) {
	t.Parallel()

	state := playback.State{Queue: []playback.Entry{{ID: 7}, {ID: 2}, {ID: 9}, {ID: 4}}}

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
	saved := playback.Saved{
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

// TestRunCanceledFirst covers a saver whose context ends before it subscribes, as at a shutdown
// during startup. A controller that still runs has its state saved once. A controller that has
// stopped has nothing left to save, which is no failure.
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

		require.NoError(t, Run(ctx, p.ctrl, db, time.Hour))

		loaded, err := Load(t.Context(), db)
		require.NoError(t, err)
		assert.Equal(t, items, loaded.Items)
	})

	t.Run("stopped", func(t *testing.T) {
		t.Parallel()

		eng := engine.NewEngine(output.DefaultSampleRate)
		ctrl := playback.New(audiotest.NewSink(eng, output.DefaultSampleRate, 4096), eng,
			open.New(source.NewRegistry(), nil, nil), playback.Options{Rand: nil, Tick: time.Hour})

		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		require.NoError(t, ctrl.Run(ctx))

		require.NoError(t, Run(ctx, ctrl, openStore(t), time.Hour))
	})
}

// TestRunSavesOnExit covers that Run saves the queue when its context is canceled, even though
// the save interval has not elapsed.
func TestRunSavesOnExit(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	p := newPlayer(t)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)

	go func() { done <- Run(ctx, p.ctrl, db, time.Hour) }()

	items := fixtures(t, "s16-44k.wav", "vorbis-44k.ogg")
	require.NoError(t, p.ctrl.Play(t.Context(), items, 1))
	require.NoError(t, p.ctrl.Pause(t.Context()))

	cancel()
	require.NoError(t, <-done)

	loaded, err := Load(t.Context(), db)
	require.NoError(t, err)
	assert.Equal(t, items, loaded.Items)
	assert.Equal(t, 1, loaded.Current)
}
